package scope

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitmick/ktonpkg"
)

func TestInvocations_MembersCountersAndNormalizerFromThePackage(t *testing.T) {
	r := newRunner(t)
	dir := filepath.Join(t.TempDir(), "jam-r")
	rr := referenceRuns(r)
	p, rev, err := BuildTool(dir, "v1", toolSrc(t, nil, nil), rr, newKey(t), Options{Clock: fixedClock()})
	if err != nil {
		t.Fatal(err)
	}
	got, sealCI, seals, err := p.SealedRevision("v1", false)
	if err != nil || got.ID != rev.ID || len(seals) != 1 || seals[0].ID != sealCI.ID {
		t.Fatalf("sealed revision %v seal %v seals %d (%v)", got, sealCI.ID, len(seals), err)
	}
	invs, norm, err := rev.Invocations()
	if err != nil {
		t.Fatal(err)
	}
	spec, _ := rev.Spectrum()
	refOut := map[string]string{}
	for _, m := range spec.Members {
		refOut[m.Name] = m.Output
	}
	byName := map[string]StepInvocation{}
	var order []string
	for _, inv := range invs {
		byName[inv.Name] = inv
		order = append(order, inv.Name)
	}
	if strings.Join(order, ",") != "lm,fit,rng" {
		t.Fatalf("members in ray order: %v", order)
	}
	fit := byName["fit"]
	if fit.Kind != "member" || fit.CommandFile.Slot != "fit.R" || fit.CommandFile.Path != "steps/fit/fit.R" ||
		len(fit.Inputs) != 1 || fit.Inputs[0].Slot != "data.csv" || fit.Inputs[0].Hash == "" ||
		fit.Output != "fit.out" || strings.Join(fit.Argv, " ") != "Rscript fit.R" || fit.Image != testToolImage {
		t.Errorf("fit %+v", fit)
	}
	if fit.Reference == nil || fit.Reference.Output != refOut["fit"] || fit.Reference.Run != rr.ByMember["fit"] {
		t.Errorf("fit reference %+v, want output %s run %s", fit.Reference, refOut["fit"], rr.ByMember["fit"])
	}
	// The call agrees with MemberInvocation, which other backends use.
	call, _ := rev.MemberInvocation("fit")
	if strings.Join(call.Argv, " ") != strings.Join(fit.Argv, " ") || call.Inputs["fit.R"] != fit.CommandFile.Hash {
		t.Errorf("MemberInvocation %+v disagrees with %+v", call, fit)
	}
	lm := byName["lm"]
	if lm.Inputs == nil || len(lm.Inputs) != 0 {
		t.Errorf("lm inputs %#v, want an empty list", lm.Inputs)
	}
	rng := byName["rng"]
	if rng.Kind != "counter" || rng.Reference == nil || rng.Reference.Run != rr.ByMember["rng"] || rng.Reference.Output == "" {
		t.Errorf("counter rng %+v / %+v", rng, rng.Reference)
	}
	if norm == nil || norm.ID != "fences" || norm.Hole != "output" || norm.CommandFile.Slot != "fences.R" ||
		len(norm.Inputs) != 0 || norm.Output != "normalized.out" {
		t.Errorf("normalizer %+v", norm)
	}
}

func TestSealedRevision_OnlyTheLatestUnlessAskedAndNothingAfterTheSeal(t *testing.T) {
	r := newRunner(t)
	dir := filepath.Join(t.TempDir(), "jam-r")
	key := newKey(t)
	if _, _, err := BuildTool(dir, "v1", toolSrc(t, nil, nil), referenceRuns(r), key, Options{Clock: fixedClock()}); err != nil {
		t.Fatal(err)
	}
	p, v2, err := BuildTool(dir, "v2", toolSrc(t, nil, nil), referenceRuns(r), key, Options{Clock: fixedClock()})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := p.SealedRevision("v1", false); err == nil || !strings.Contains(err.Error(), "--not-latest") {
		t.Errorf("v1 without --not-latest: %v", err)
	}
	if got, _, _, err := p.SealedRevision("v1", true); err != nil || got.Label != "v1" {
		t.Errorf("v1 with --not-latest: %v (%v)", got, err)
	}
	if got, _, _, err := p.SealedRevision("v2", false); err != nil || got.ID != v2.ID {
		t.Errorf("v2: %v (%v)", got, err)
	}
	// A claim after the seal: what would be read is not what was sealed.
	if _, err := v2.Claim(v2.ID, Image, map[string]any{"value": "oci://example/other@sha256:00"}); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := p.SealedRevision("v2", false); err == nil || !strings.Contains(err.Error(), "after its last seal") {
		t.Errorf("claims after the seal: %v", err)
	}
}

func TestRenderStep_Refuses(t *testing.T) {
	cmd := ktonpkg.Input{Slot: "a.R", Hash: "sha256:aa", Variable: "command-file"}
	step := func(args string, outs []string, ins ...ktonpkg.Input) *ktonpkg.Step {
		return &ktonpkg.Step{ID: "a", Inputs: ins, Outputs: outs,
			Protocol: ktonpkg.Protocol{Command: &ktonpkg.Command{Args: args}}}
	}
	for name, c := range map[string]struct {
		st   *ktonpkg.Step
		want string
	}{
		"no command file":   {step("Rscript\n<command-file>", []string{"a.out"}, ktonpkg.Input{Slot: "d.csv", Hash: "sha256:dd"}), "no command-file input"},
		"two command files": {step("Rscript\n<command-file>", []string{"a.out"}, cmd, cmd), "two command files"},
		"no output":         {step("Rscript\n<command-file>", nil, cmd), "no output"},
		"unresolved":        {step("Rscript\n<command-file>\n<licence>", []string{"a.out"}, cmd), "<licence> is not resolved"},
		"no command at all": {&ktonpkg.Step{ID: "a", Inputs: []ktonpkg.Input{cmd}, Outputs: []string{"a.out"}}, "no command"},
	} {
		if _, _, _, err := renderStep(c.st); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
	_, _, argv, err := renderStep(step("sh\n-c\nrun \"$0\" \"$1\"\n<command-file>\n<output>", []string{"a.out"}, cmd))
	if err != nil || strings.Join(argv, "|") != `sh|-c|run "$0" "$1"|a.R|a.out` {
		t.Errorf("render %q (%v)", argv, err)
	}
}
