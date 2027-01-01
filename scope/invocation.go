package scope

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/gitmick/ktonpkg"
	pregistry "kton.dev/plankton/registry"
	"path/filepath"
)

// Invocations: how each member of a tool revision runs, read from the package, for a backend that runs
// the members itself (the TQ's declare step: the ray must be the package's, not derived; qm-oversight R3).

// StagedFile is one staged file of a step: the slot it is staged under, its path in the tool source, its hash.
type StagedFile struct {
	Slot string `json:"slot"`
	Path string `json:"path,omitempty"`
	Hash string `json:"hash"`
}

// InvocationReference is the reference a member's or counter's output is compared with: the output hash and the
// recorded run that made it. Of a member with further steps it is the last step's.
type InvocationReference struct {
	Output string `json:"output"`
	Run    string `json:"run"`
}

// StepInvocation is one member or counter of a tool revision. Kind is "member" (in the spectrum) or
// "counter" (a step of the ray that is not); Argv is the frame rendered as MemberInvocation renders it.
type StepInvocation struct {
	Name        string       `json:"name"`
	Kind        string       `json:"kind"`
	Image       string       `json:"image"`
	CommandFile StagedFile   `json:"command_file"`
	Inputs      []StagedFile `json:"inputs"`
	Output      string       `json:"output"`
	Argv        []string     `json:"argv"`
	// Then are the steps that follow the run, in order: the output of the one before is staged under each
	// one's Hole. Reference is compared with what the last of them writes.
	Then      []NormalizerCall     `json:"then,omitempty"`
	Reference *InvocationReference `json:"reference"`
}

// NormalizerCall is a step that reads another one's output, staged under Hole: a normaliser or a
// comparator.
type NormalizerCall struct {
	ID          string       `json:"id"`
	Image       string       `json:"image"`
	CommandFile StagedFile   `json:"command_file"`
	Inputs      []StagedFile `json:"inputs"`
	Hole        string       `json:"hole"`
	Output      string       `json:"output"`
	Argv        []string     `json:"argv"`
}

// Invocations lists every member and counter of the revision in ray order, each with the steps that
// follow its run, and the normaliser an older revision names beside its members (nil without one; a
// tool-wide normaliser is a step of every member). It refuses, rather than leaving a gap: a step
// without a command file or an output, a placeholder the frame leaves unresolved, a spectrum member
// without a step, a step whose kind disagrees with its reference run's counter flag, a member without
// a reference run.
func (r *Revision) Invocations() ([]StepInvocation, *NormalizerCall, error) {
	ray, err := r.Ray()
	if err != nil {
		return nil, nil, err
	}
	spec, err := r.Spectrum()
	if err != nil {
		return nil, nil, err
	}
	if spec == nil {
		return nil, nil, fmt.Errorf("revision %s has no spectrum: not a tool revision", r.Label)
	}
	inSpectrum := map[string]string{} // member -> reference output
	for _, m := range spec.Members {
		inSpectrum[m.Name] = m.Output
	}
	runs, err := r.referenceRuns()
	if err != nil {
		return nil, nil, err
	}
	runOf := map[string]string{}
	counterFlag := map[string]bool{}
	for _, run := range runs {
		m, step := str(run.Object["member"]), str(run.Object["step"])
		if m == "" {
			continue
		}
		if step == "" {
			step = m
		}
		if prev, ok := runOf[step]; ok {
			return nil, nil, fmt.Errorf("member %s has two reference runs (%s, %s)", step, short(prev), short(run.ID))
		}
		runOf[step] = run.ID
		b, _ := run.Object["counter"].(bool)
		counterFlag[m] = b
	}
	holeStep, probs := holeSteps(ray)
	chains, chainProbs := memberChains(ray)
	probs = append(probs, chainProbs...)
	var reg *pregistry.Registry // opened only when a counter needs its run's output hash
	var out []StepInvocation
	var norm *NormalizerCall
	steps := map[string]bool{}
	for i := range ray.Steps {
		st := &ray.Steps[i]
		steps[st.ID] = true
		if _, isNorm := holeStep[st.ID]; !isNorm && chains[st.ID] == nil {
			continue // it follows a member's run and is rendered with it
		}
		cmd, others, argv, err := renderStep(st)
		if err != nil {
			probs = append(probs, err.Error())
			continue
		}
		if _, isNorm := holeStep[st.ID]; isNorm {
			if norm != nil {
				probs = append(probs, fmt.Sprintf("two normaliser steps (%s, %s)", norm.ID, st.ID))
				continue
			}
			norm = holeCall(st, holeStep[st.ID], cmd, others, argv)
			continue
		}
		inv := StepInvocation{Name: st.ID, Kind: "counter", Image: st.Protocol.Image, CommandFile: cmd,
			Inputs: others, Output: st.Outputs[0], Argv: argv}
		last := st
		for _, next := range chains[st.ID][1:] {
			call, err := followCall(next)
			if err != nil {
				probs = append(probs, err.Error())
				continue
			}
			inv.Then = append(inv.Then, *call)
			last = next
		}
		refOut, member := inSpectrum[st.ID]
		if member {
			inv.Kind = "member"
		}
		run, hasRun := runOf[last.ID]
		if hasRun && counterFlag[st.ID] == member {
			probs = append(probs, fmt.Sprintf("%s: the spectrum says %s, its reference run's counter flag says %v",
				st.ID, inv.Kind, counterFlag[st.ID]))
			continue
		}
		switch {
		case member && !hasRun:
			probs = append(probs, fmt.Sprintf("member %s has no reference run", st.ID))
			continue
		case member:
			inv.Reference = &InvocationReference{Output: refOut, Run: run}
		case hasRun:
			if reg == nil {
				if reg, err = pregistry.Open(filepath.Join(r.P.Dir, PlanktonDir)); err != nil {
					return nil, nil, err
				}
			}
			f, ok := reg.Foton(run)
			if !ok {
				probs = append(probs, fmt.Sprintf("counter %s: its run %s is not in the package", st.ID, short(run)))
				continue
			}
			for _, o := range f.Outputs {
				if path.Base(o.Path) == path.Base(last.Outputs[0]) {
					inv.Reference = &InvocationReference{Output: o.Hash, Run: run}
				}
			}
			if inv.Reference == nil {
				probs = append(probs, fmt.Sprintf("counter %s: its run %s has no output %s", st.ID, short(run), last.Outputs[0]))
				continue
			}
		}
		out = append(out, inv)
	}
	var missing []string
	for m := range inSpectrum {
		if !steps[m] {
			missing = append(missing, m)
		}
	}
	sort.Strings(missing)
	for _, m := range missing {
		probs = append(probs, fmt.Sprintf("spectrum member %s has no step", m))
	}
	if len(probs) > 0 {
		return nil, nil, fmt.Errorf("%s", strings.Join(probs, "; "))
	}
	return out, norm, nil
}

// followCall renders a step that follows a member's run.
func followCall(st *ktonpkg.Step) (*NormalizerCall, error) {
	cmd, others, argv, err := renderStep(st)
	if err != nil {
		return nil, err
	}
	hole := ""
	for _, in := range st.Inputs {
		if _, _, ok := ktonpkg.ParseUpstream(in.From); ok {
			hole = in.Slot
		}
	}
	return holeCall(st, hole, cmd, others, argv), nil
}

// holeCall is a step that reads another one's output under hole.
func holeCall(st *ktonpkg.Step, hole string, cmd StagedFile, others []StagedFile, argv []string) *NormalizerCall {
	staged := []StagedFile{} // the hole is filled by the other step's output, not staged from the package
	for _, f := range others {
		if f.Slot != hole {
			staged = append(staged, f)
		}
	}
	return &NormalizerCall{ID: st.ID, Image: st.Protocol.Image, CommandFile: cmd, Inputs: staged,
		Hole: hole, Output: st.Outputs[0], Argv: argv}
}

// renderStep splits a step's inputs into its command file and the others and renders its frame: each
// <variable> line becomes the slot bound to it, <output> the step's output. A line left in <...> is
// refused, as is a step without exactly one command file or without an output.
func renderStep(st *ktonpkg.Step) (StagedFile, []StagedFile, []string, error) {
	var cmd *StagedFile
	others := []StagedFile{}
	vars := map[string]string{}
	for _, in := range st.Inputs {
		f := StagedFile{Slot: in.Slot, Path: in.Path, Hash: in.Hash}
		if in.Variable != "" {
			vars[in.Variable] = in.Slot
		}
		if in.Variable == "command-file" {
			if cmd != nil {
				return StagedFile{}, nil, nil, fmt.Errorf("step %s has two command files", st.ID)
			}
			cmd = &f
			continue
		}
		others = append(others, f)
	}
	if cmd == nil {
		return StagedFile{}, nil, nil, fmt.Errorf("step %s has no command-file input", st.ID)
	}
	if len(st.Outputs) == 0 || st.Outputs[0] == "" {
		return StagedFile{}, nil, nil, fmt.Errorf("step %s has no output", st.ID)
	}
	if st.Protocol.Command == nil {
		return StagedFile{}, nil, nil, fmt.Errorf("step %s has no command", st.ID)
	}
	var argv []string
	for _, l := range strings.Split(st.Protocol.Command.Args, "\n") {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		if strings.HasPrefix(l, "<") && strings.HasSuffix(l, ">") {
			if v, ok := vars[l[1:len(l)-1]]; ok {
				l = v
			} else if l == "<output>" {
				l = st.Outputs[0]
			} else {
				return StagedFile{}, nil, nil, fmt.Errorf("step %s: the frame's %s is not resolved", st.ID, l)
			}
		}
		argv = append(argv, l)
	}
	return *cmd, others, argv, nil
}

// SealedRevision is the revision a consumer may run: by default only the one Sealed returns (the
// latest sealed). With notLatest another label is allowed, if it has a seal. Either way the revision
// must not have claims after its last seal: what is read is what was sealed. It returns the revision,
// its last seal and every seal of it (a revision can carry several at one head).
func (p *Package) SealedRevision(label string, notLatest bool) (*Revision, ClaimInfo, []ClaimInfo, error) {
	latest, _, err := p.Sealed()
	if err != nil {
		return nil, ClaimInfo{}, nil, err
	}
	r := latest
	if label != latest.Label {
		if !notLatest {
			return nil, ClaimInfo{}, nil, fmt.Errorf("%s is not the package's latest sealed revision (%s); --not-latest allows it", label, latest.Label)
		}
		if r, err = p.Revision(label); err != nil {
			return nil, ClaimInfo{}, nil, err
		}
	}
	seals, err := p.Seals()
	if err != nil {
		return nil, ClaimInfo{}, nil, err
	}
	var mine []ClaimInfo
	for _, s := range seals {
		if s.Subject == r.ID {
			mine = append(mine, s)
		}
	}
	if len(mine) == 0 {
		return nil, ClaimInfo{}, nil, fmt.Errorf("revision %s is not sealed", label)
	}
	last := mine[len(mine)-1]
	head, err := p.head(r.ID)
	if err != nil {
		return nil, ClaimInfo{}, nil, err
	}
	if str(last.Object["hash"]) != head {
		return nil, ClaimInfo{}, nil, fmt.Errorf("revision %s has claims after its last seal (sealed %s, head %s)", label, short(str(last.Object["hash"])), short(head))
	}
	return r, last, mine, nil
}

// holeSteps maps each step a ray hole points to (the normaliser) to the hole's slot. A step with two
// holes is refused rather than one of them silently taken (kton-review, nit on #11).
func holeSteps(ray *ktonpkg.Ray) (map[string]string, []string) {
	out := map[string]string{}
	var probs []string
	for _, h := range ray.Holes {
		if _, ok := out[h.Step]; ok {
			probs = append(probs, fmt.Sprintf("step %s has two holes", h.Step))
		}
		out[h.Step] = h.Slot
	}
	return out, probs
}
