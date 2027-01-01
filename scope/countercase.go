package scope

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gitmick/ktonpkg"
	"kton.dev/plankton/core"
	pregistry "kton.dev/plankton/registry"
)

// Counter-cases of steps. A comparator that always says "within", or a normaliser that drops the
// numbers, would make every candidate match. So each step that follows a member's run has at least one
// counter-case: an input the step must not take for the member's. The step is run on it like on the
// member's output, and what it writes must differ from what it wrote for the member.
//
// A counter-case is no member of the spectrum, and the spectrum's id does not depend on it: another
// one tests the same class of tools better and does not make another class.

// StepCounter is one counter-case of a step in tool.json.
type StepCounter struct {
	Name string `json:"name"`
	// File is given to the step under its hole, in place of the output of the step before.
	File string `json:"file"`
	// Of is the member the counter-case belongs to. The tool-wide normaliser follows every member, so
	// its counter-cases must say it: File is that member's raw output with one number changed. Against
	// another member's output the step's output differs anyway, which tests nothing.
	Of string `json:"of,omitempty"`
}

// RunCounterCase is the kind of a run of a step on a counter-case.
const RunCounterCase = "counter-case"

// RoleCounterCase is the file a counter-case gives to its step.
const RoleCounterCase = "counter-case"

// CounterRunID names the run of a counter-case in ReferenceRuns: <member>.<step>/<name>.
func CounterRunID(step, name string) string { return step + "/" + name }

// sourceCase is a counter-case with its step in the ray.
type sourceCase struct {
	StepCounter
	step, member, output string
}

func (c sourceCase) id() string { return CounterRunID(c.step, c.Name) }

// cases are the counter-cases of all steps in tool.json.
func (s *ToolSource) cases() []sourceCase {
	var out []sourceCase
	if n := s.Normalizer; n != nil {
		for _, c := range n.Counter {
			out = append(out, sourceCase{c, ToolStepID(c.Of, n.ID), c.Of, n.Output})
		}
	}
	for _, m := range s.Members {
		for _, n := range m.Steps {
			for _, c := range n.Counter {
				out = append(out, sourceCase{c, ToolStepID(m.Name, n.ID), m.Name, n.Output})
			}
		}
	}
	return out
}

// caseProblems checks the counter-cases in tool.json.
func (s *ToolSource) caseProblems() []string {
	var out []string
	add := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	inSpectrum, taken := map[string]bool{}, map[string]bool{}
	for _, m := range s.Members {
		inSpectrum[m.Name] = !m.Counter
		for _, id := range s.stepIDs(m) {
			taken[id] = true
		}
	}
	if n := s.Normalizer; n != nil {
		if len(n.Counter) == 0 {
			add("normalizer has no counter-case")
		}
		for _, c := range n.Counter {
			if !inSpectrum[c.Of] {
				add("normalizer: counter-case %s: of %q is no member of the spectrum", c.Name, c.Of)
			}
		}
	}
	for _, m := range s.Members {
		for _, n := range m.Steps {
			if m.Counter {
				if len(n.Counter) > 0 {
					add("member %s is not in the spectrum: its step %s has no counter-cases", m.Name, n.ID)
				}
				continue
			}
			if len(n.Counter) == 0 {
				add("member %s: step %s has no counter-case", m.Name, n.ID)
			}
			for _, c := range n.Counter {
				if c.Of != "" {
					add("member %s: step %s: counter-case %s: only the tool-wide normaliser's say of", m.Name, n.ID, c.Name)
				}
			}
		}
	}
	for _, c := range s.cases() {
		if !toolStepName.MatchString(c.Name) {
			add("step %s: counter-case name %q may have only letters, digits, . _ and -", c.step, c.Name)
		}
		if c.File == "" {
			add("step %s: counter-case %s needs a file", c.step, c.Name)
		}
		if taken[c.id()] {
			add("step %s: the counter-case id %s is taken", c.step, c.id())
		}
		taken[c.id()] = true
	}
	return out
}

// addCase puts a counter-case into the revision: the file and the step's run on it.
func (r *Revision) addCase(c sourceCase, body []byte, run *measuredRun) error {
	h, err := r.P.PutBlob(body)
	if err != nil {
		return err
	}
	if _, err := r.Claim(h, PartOf, member(RoleCounterCase, map[string]any{"step": c.step, "name": c.Name, "path": c.File})); err != nil {
		return err
	}
	obj := map[string]any{"step": c.step, "member": c.member, "case": c.Name, "file": h}
	if c.Of != "" {
		obj["of"] = c.Of
	}
	_, err = r.AddRun(run.env, run.pub, RunCounterCase, obj, run.outputs)
	return err
}

// CounterCase is one counter-case as the package has it, for a backend that runs it again. File is
// staged under Call.Hole; what the step writes must be Reference.Output, byte for byte.
type CounterCase struct {
	Step      string              `json:"step"` // the step's id in the ray
	Potential string              `json:"potential"`
	Name      string              `json:"name"`
	Member    string              `json:"member"`
	Of        string              `json:"of,omitempty"` // as tool.json says it, for the tool-wide normaliser
	File      string              `json:"file"`
	Reference InvocationReference `json:"reference"`
	Call      NormalizerCall      `json:"call"`
}

// CounterCases are the revision's counter-cases, by step and name.
func (r *Revision) CounterCases() ([]CounterCase, error) {
	runs, err := r.runsOf(RunCounterCase)
	if err != nil || len(runs) == 0 {
		return nil, err
	}
	ray, err := r.Ray()
	if err != nil {
		return nil, err
	}
	reg, err := pregistry.Open(filepath.Join(r.P.Dir, PlanktonDir))
	if err != nil {
		return nil, err
	}
	var out []CounterCase
	for _, run := range runs {
		o := run.Object
		c := CounterCase{Step: str(o["step"]), Name: str(o["case"]), Member: str(o["member"]), Of: str(o["of"]), File: str(o["file"])}
		st := ray.Step(c.Step)
		if st == nil {
			return nil, fmt.Errorf("counter-case %s is of %q, which is no step", c.Name, c.Step)
		}
		if c.Potential, err = ray.FotonID(st.ID, nil, nil); err != nil {
			return nil, err
		}
		call, err := followCall(st)
		if err != nil {
			return nil, err
		}
		c.Call = *call
		output, probs := stepRun(reg, st, run.ID, c.File, "the counter-case's file")
		if len(probs) > 0 {
			return nil, fmt.Errorf("counter-case %s: %s", c.Name, strings.Join(probs, "; "))
		}
		c.Reference = InvocationReference{Output: output, Run: run.ID}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		return CounterRunID(out[i].Step, out[i].Name) < CounterRunID(out[j].Step, out[j].Name)
	})
	return out, nil
}

// counterCaseProblems checks that every step that follows the run of a spectrum member has a
// counter-case, and that each one is the same step run on another input with another result: the run
// read the step's fixed files (or a stricter comparator could pass it) and the counter-case's file, and
// wrote something, which is not what the step wrote for the member. The tool-wide normaliser, one
// potential after every member, needs one counter-case in all. What the same step reads for another
// member is no counter-case: two members differ anyway. That the file is close to the member's output,
// one number changed, is not checked; a person has to look at that. Steps are found through the members, so
// an older revision, whose normaliser stands beside them, needs none.
//
// As in ChainProblems, the command of a run is not checked; running the counter-case again does that.
func (r *Revision) counterCaseProblems(reg *pregistry.Registry, ray *ktonpkg.Ray, spec *ktonpkg.Spectrum, runOf map[string]string, cases []runClaim) []string {
	var out []string
	add := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	chains, probs := memberChains(ray)
	if len(probs) > 0 {
		return nil // chainedReferenceProblems reports them
	}
	toolWide, err := r.ToolWideNormalizer()
	if err != nil {
		return []string{err.Error()}
	}
	files, err := r.partsOf(RoleCounterCase)
	if err != nil {
		return []string{err.Error()}
	}
	type place struct {
		member   string
		before   *ktonpkg.Step
		toolWide bool
	}
	places := map[string]place{}
	inSpectrum := map[string]bool{}
	for _, m := range spec.Members {
		inSpectrum[m.Name] = true
	}
	// What each step reads for the members, in the spectrum or not: potential id -> file -> member.
	reads, potential := map[string]map[string]string{}, map[string]string{}
	for _, name := range sortedKeys(chains) {
		for i, st := range chains[name] {
			if i == 0 {
				continue
			}
			id, err := ray.FotonID(st.ID, nil, nil)
			if err != nil {
				add("step %s: %v", st.ID, err)
				continue
			}
			before := chains[name][i-1]
			potential[st.ID] = id
			if reads[id] == nil {
				reads[id] = map[string]string{}
			}
			if h := runOutput(reg, before, runOf[before.ID]); h != "" && reads[id][h] == "" {
				reads[id][h] = name
			}
			if inSpectrum[name] {
				places[st.ID] = place{name, before, i == 1 && toolWide != "" && id == toolWide}
			}
		}
	}
	has, toolWideHas, seen := map[string]bool{}, false, map[string]bool{}
	for _, run := range cases {
		o := run.Object
		step, name, file := str(o["step"]), str(o["case"]), str(o["file"])
		at, ok := places[step]
		if !ok {
			add("counter-case %s is of %q, which follows no member of the spectrum", name, step)
			continue
		}
		has[step] = true
		toolWideHas = toolWideHas || at.toolWide
		where := fmt.Sprintf("step %s: counter-case %s", step, name)
		if seen[CounterRunID(step, name)] {
			add("%s is there twice", where)
		}
		seen[CounterRunID(step, name)] = true
		if member := str(o["member"]); member != at.member {
			add("%s: names the member %q, the step follows %s", where, member, at.member)
		}
		if _, ok := files[file]; !ok {
			add("%s: its file %s is not in the package", where, short(file))
		}
		st := ray.Step(step)
		got, probs := stepRun(reg, st, run.ID, file, "the counter-case's file")
		for _, p := range probs {
			add("counter-case %s: %s", name, p)
		}
		if got == core.HashBytes(nil) {
			add("%s: its run wrote an empty %s; a run that failed is no counter-case", where, st.Outputs[0])
		}
		if runOutput(reg, at.before, runOf[at.before.ID]) == file {
			add("%s: its file is what the step reads for member %s", where, at.member)
		} else if other := reads[potential[step]][file]; other != "" {
			add("%s: its file is what the step reads for member %s, whose output differs anyway", where, other)
		} else if got != "" && got == runOutput(reg, st, runOf[step]) {
			add("%s: the step writes the same as for member %s, so it does not tell them apart", where, at.member)
		}
	}
	for _, id := range sortedKeys(places) {
		if !has[id] && !(places[id].toolWide && toolWideHas) {
			add("step %s has no counter-case", id)
		}
	}
	return out
}

// runOutput is the hash of what the run wrote as the step's output, empty if it is not there.
func runOutput(reg *pregistry.Registry, st *ktonpkg.Step, run string) string {
	f, ok := reg.Foton(run)
	if !ok {
		return ""
	}
	return outputOf(f, st.Outputs[0])
}
