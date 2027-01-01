package scope

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/gitmick/ktonpkg"
	"kton.dev/plankton/core"
	pregistry "kton.dev/plankton/registry"
)

// A member of a tool package is a ray: its run, then the tool-wide normaliser, then the member's own
// steps, each reading what the one before wrote. The member's reference is the last step's output, so
// the spectrum is compared byte for byte at every level, and what a normaliser drops or a comparator
// allows is in the package as a step, not in the check.
//
//	run -> tool-wide normaliser -> the member's normaliser -> the member's comparator
//
// Spectrum.Normalizer, one normaliser beside the members, is no longer written. Revisions that have it
// are read as before.

// ToolStepID is the id, in the package's ray, of a step that follows a member's run.
func ToolStepID(member, step string) string { return member + "." + step }

// toolStepName is what a step's own id may be: it goes into file names.
var toolStepName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// chain are the steps that follow the member's run.
func (s *ToolSource) chain(m ToolMember) []ToolNormalizer {
	var out []ToolNormalizer
	if s.Normalizer != nil {
		out = append(out, *s.Normalizer)
	}
	return append(out, m.Steps...)
}

// stepIDs are the ids of the member's steps in the ray, its run first.
func (s *ToolSource) stepIDs(m ToolMember) []string {
	out := []string{m.Name}
	for _, n := range s.chain(m) {
		out = append(out, ToolStepID(m.Name, n.ID))
	}
	return out
}

// problems checks the step by itself; where names it in the messages.
func (n *ToolNormalizer) problems(where string) []string {
	var out []string
	add := func(format string, args ...any) { out = append(out, where+" "+fmt.Sprintf(format, args...)) }
	if n.ID == "" || n.File == "" || n.Hole == "" || n.Output == "" {
		add("needs id, file, hole and output")
	}
	if n.ID != "" && !toolStepName.MatchString(n.ID) {
		add("id %q may have only letters, digits, . _ and -", n.ID)
	}
	if n.Image != "" || n.Command != "" {
		if !pinnedImage.MatchString(n.Image) {
			add("image %q is not oci://<repo>@sha256:<hex>", n.Image)
		}
		if !strings.Contains(n.Command, "<command-file>") {
			add("command does not name <command-file>")
		}
	}
	// Each file has a slot of its own. With the output of the step before staged over the reference, a
	// comparator would compare a file with itself.
	slots := map[string]bool{path.Base(n.File): true}
	for _, s := range append([]string{n.Hole, n.Output}, n.Inputs...) {
		if b := path.Base(s); s != "" && slots[b] {
			add("has two files named %q", b)
		} else {
			slots[b] = true
		}
	}
	return out
}

// stepProblems checks the members' own steps and the ids all steps get in the ray; members are the
// members' names.
func (s *ToolSource) stepProblems(members map[string]bool) []string {
	var out []string
	ids := map[string]string{} // id in the ray -> the member it belongs to
	for _, m := range s.Members {
		chain, output := s.chain(m), m.Output
		for i := range m.Steps {
			out = append(out, m.Steps[i].problems(fmt.Sprintf("member %s: step %s", m.Name, m.Steps[i].ID))...)
		}
		for _, n := range chain {
			if strings.Contains(output, ":") { // upstream:<step>:<slot> is split at the last colon
				out = append(out, fmt.Sprintf("member %s: step %s cannot read the output %q, which has a colon", m.Name, n.ID, output))
			}
			output = n.Output
			id := ToolStepID(m.Name, n.ID)
			switch {
			case ids[id] == m.Name:
				out = append(out, fmt.Sprintf("member %s has the step %q twice", m.Name, n.ID))
			case ids[id] != "" || members[id]:
				out = append(out, fmt.Sprintf("member %s: the id %s of its step %s is taken", m.Name, id, n.ID))
			}
			ids[id] = m.Name
		}
	}
	return out
}

// chainStep is the step n of a member's ray, reading the output slot of the step prev. The hole and the
// output follow its command frame as the last two arguments.
func (s *ToolSource) chainStep(m ToolMember, n ToolNormalizer, prev, slot string, read func(string) ([]byte, error), bodies map[string][]byte) (*ktonpkg.Step, error) {
	pinned := func(file, variable string) (ktonpkg.Input, error) {
		body, err := read(file)
		if err != nil {
			return ktonpkg.Input{}, fmt.Errorf("member %s: step %s: %w", m.Name, n.ID, err)
		}
		h := core.HashBytes(body)
		bodies[h] = body
		return ktonpkg.Input{Slot: path.Base(file), Path: file, Hash: h, Variable: variable}, nil
	}
	image, frame := s.Image, s.Command
	if n.Image != "" {
		image, frame = n.Image, n.Command
	}
	cmd, err := pinned(n.File, "command-file")
	if err != nil {
		return nil, err
	}
	st := &ktonpkg.Step{ID: ToolStepID(m.Name, n.ID), Label: "Step " + n.ID, Rationale: n.Rationale,
		Protocol: ktonpkg.Protocol{Image: image, Command: &ktonpkg.Command{Args: frame + "\n" + n.Hole + "\n" + n.Output}},
		Inputs:   []ktonpkg.Input{cmd, {Slot: n.Hole, From: ktonpkg.FromUpstream + prev + ":" + slot}},
		Outputs:  []string{n.Output}}
	for _, f := range n.Inputs {
		in, err := pinned(f, "")
		if err != nil {
			return nil, err
		}
		st.Inputs = append(st.Inputs, in)
	}
	return st, nil
}

// ToolWideNormalizer is the potential id of the tool-wide normaliser, the step that follows every
// member's run; empty without one. It is the id a claim about the normaliser is made on. A revision
// that still names its normaliser in the spectrum has none here.
func (r *Revision) ToolWideNormalizer() (string, error) {
	var f toolFacts
	_, err := r.jsonPart(RoleTool, &f)
	return f.Normalizer, err
}

// memberChains are the steps of each member's ray in order, by the member's name. A step with a hole
// is the normaliser of an older revision and belongs to no member.
func memberChains(ray *ktonpkg.Ray) (map[string][]*ktonpkg.Step, []string) {
	var probs []string
	next := map[string]*ktonpkg.Step{}
	var roots []*ktonpkg.Step
	holes, _ := holeSteps(ray)
	for i := range ray.Steps {
		st := &ray.Steps[i]
		if _, ok := holes[st.ID]; ok {
			continue
		}
		var up []string
		for _, in := range st.Inputs {
			if step, _, ok := ktonpkg.ParseUpstream(in.From); ok {
				up = append(up, step)
			}
		}
		switch {
		case len(up) == 0:
			roots = append(roots, st)
		case len(up) > 1:
			probs = append(probs, fmt.Sprintf("step %s reads %d other steps; a member's steps follow one another", st.ID, len(up)))
		case next[up[0]] != nil:
			probs = append(probs, fmt.Sprintf("steps %s and %s both follow %s", next[up[0]].ID, st.ID, up[0]))
		default:
			next[up[0]] = st
		}
	}
	out := map[string][]*ktonpkg.Step{}
	for _, st := range roots {
		for s := st; s != nil; s = next[s.ID] {
			out[st.ID] = append(out[st.ID], s)
		}
	}
	return out, probs
}

// MemberRayID is the id of a member's ray: its steps' potentials in order. It is in the spectrum as the
// member's model, so that the spectrum's id covers what the member's output does not show: with
// another tolerance a comparator still says "within", and it is another class of tools.
//
// The member's name, the steps' names and what is said about them are not in it. The same ray in another
// package has the same id, which is how a member is recognised across spectra.
func (r *Revision) MemberRayID(member string) (string, error) {
	ray, err := r.Ray()
	if err != nil {
		return "", err
	}
	return memberRayID(ray, member)
}

func memberRayID(ray *ktonpkg.Ray, member string) (string, error) {
	chains, probs := memberChains(ray)
	if len(probs) > 0 {
		return "", fmt.Errorf("%s", strings.Join(probs, "; "))
	}
	if chains[member] == nil {
		return "", fmt.Errorf("no member %q", member)
	}
	steps := []any{}
	for _, st := range chains[member] {
		id, err := ray.FotonID(st.ID, nil, nil)
		if err != nil {
			return "", err
		}
		steps = append(steps, id)
	}
	b, err := core.CanonValue(map[string]any{"format": "kton-member-ray/1", "steps": steps})
	if err != nil {
		return "", err
	}
	return core.HashBytes(b), nil
}

// ChainProblems checks that runs, one per step of the member's ray in order, are that ray: each run
// read the step's fixed files, and each after the first read, under the step's hole, what the run
// before it wrote. The spectrum check compares only the last output, so without this a comparator
// could be given the reference twice and say that it matches.
//
// It does not check where a run took place or with which command: both are in the run's record, in its
// executor's form. A run with the right files and the command "echo within" passes here.
func (r *Revision) ChainProblems(reg *pregistry.Registry, member string, runs []string) []string {
	ray, err := r.Ray()
	if err != nil {
		return []string{err.Error()}
	}
	chains, probs := memberChains(ray)
	if len(probs) > 0 {
		return probs
	}
	if chains[member] == nil {
		return []string{fmt.Sprintf("no member %q", member)}
	}
	return chainProblems(reg, chains[member], runs)
}

func chainProblems(reg *pregistry.Registry, steps []*ktonpkg.Step, runs []string) []string {
	if len(runs) != len(steps) {
		return []string{fmt.Sprintf("member %s has %d steps, got %d runs", steps[0].ID, len(steps), len(runs))}
	}
	var out []string
	before, what := "", ""
	for i, st := range steps {
		wrote, probs := stepRun(reg, st, runs[i], before, what)
		out = append(out, probs...)
		if wrote == "" {
			return out
		}
		before, what = wrote, "the output of "+st.ID
	}
	return out
}

// stepRun checks that run is the step st: it read the step's fixed files and, under its hole, the file
// before, which what describes. It returns the hash of the step's output, empty if the run has none.
func stepRun(reg *pregistry.Registry, st *ktonpkg.Step, run, before, what string) (string, []string) {
	var out []string
	add := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	f, ok := reg.Foton(run)
	if !ok {
		add("step %s: run %s is not in the registry", st.ID, short(run))
		return "", out
	}
	slots := map[string]bool{}
	for _, in := range st.Inputs {
		slots[path.Base(in.Slot)] = true
	}
	read := map[string]string{}
	for _, in := range f.Inputs {
		b := path.Base(in.Path)
		// Which of two files of one name the step used, the record does not say.
		if h, ok := read[b]; ok && h != in.Hash && slots[b] {
			add("step %s: run %s read two different files named %s", st.ID, short(run), b)
		}
		read[b] = in.Hash
	}
	for _, in := range st.Inputs {
		want, which := in.Hash, "the package's file"
		if !in.Pinned() {
			want, which = before, what
		}
		if got := read[path.Base(in.Slot)]; got != want {
			add("step %s: run %s read %s as %s, not %s (%s)", st.ID, short(run), shortOrNothing(got), in.Slot, which, short(want))
		}
	}
	wrote := outputOf(f, st.Outputs[0])
	if wrote == "" {
		add("step %s: run %s has no output %s", st.ID, short(run), st.Outputs[0])
	}
	for _, o := range f.Outputs {
		if path.Base(o.Path) == path.Base(st.Outputs[0]) && o.Hash != wrote {
			add("step %s: run %s wrote two different files named %s", st.ID, short(run), path.Base(o.Path))
			break
		}
	}
	return wrote, out
}

// outputOf is the hash of the record's output with the name of output, the last one if there are more.
func outputOf(f *core.Foton, output string) string {
	h := ""
	for _, o := range f.Outputs {
		if path.Base(o.Path) == path.Base(output) {
			h = o.Hash
		}
	}
	return h
}

func shortOrNothing(h string) string {
	if h == "" {
		return "nothing"
	}
	return short(h)
}

// chainedReferenceProblems checks the reference runs of every member with further steps: one run per
// step, following one another, and the spectrum's reference is what the last one wrote. A counter-case
// may be without runs.
func chainedReferenceProblems(reg *pregistry.Registry, ray *ktonpkg.Ray, spec *ktonpkg.Spectrum, runOf map[string]string) []string {
	chains, out := memberChains(ray)
	reference := map[string]string{}
	for _, m := range spec.Members {
		reference[m.Name] = m.Output
	}
	for _, name := range sortedKeys(chains) {
		steps := chains[name]
		if len(steps) == 1 {
			continue
		}
		var runs, without []string
		for _, st := range steps {
			if runOf[st.ID] == "" {
				without = append(without, st.ID)
			}
			runs = append(runs, runOf[st.ID])
		}
		want, member := reference[name]
		if len(without) == len(steps) && !member {
			continue
		}
		if len(without) > 0 {
			out = append(out, fmt.Sprintf("member %s has no reference run of %s", name, strings.Join(without, ", ")))
			continue
		}
		out = append(out, chainProblems(reg, steps, runs)...)
		if !member {
			continue
		}
		last, ok := reg.Foton(runs[len(runs)-1])
		hit := false
		for _, o := range last.Outputs {
			hit = hit || ok && path.Base(o.Path) == path.Base(steps[len(steps)-1].Outputs[0]) && o.Hash == want
		}
		if !hit {
			out = append(out, fmt.Sprintf("member %s: reference %s is not what its last step %s wrote", name, short(want), steps[len(steps)-1].ID))
		}
	}
	sort.Strings(out)
	return out
}
