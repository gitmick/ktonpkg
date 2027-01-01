package scope

import (
	"crypto/ed25519"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitmick/ktonpkg"
	"kton.dev/plankton/core"
	pregistry "kton.dev/plankton/registry"
)

const (
	roundR     = "x <- commandArgs(TRUE); writeLines(format(round(as.numeric(readLines(x[1])))), x[2])\n"
	compareSh  = "# compare reference.txt and $1 within tolerance.txt; write the verdict to $2\n"
	compareImg = "oci://docker.io/library/busybox@sha256:" + "2222222222222222222222222222222222222222222222222222222222222222"
)

// chainSrc is toolSrc with two own steps for fit, a normaliser and a comparator.
func chainSrc(t *testing.T, edit func(fit map[string]any), files map[string]string) string {
	return chainSrcOf(t, func(m map[string]any) {
		if edit != nil {
			edit(m["members"].([]map[string]any)[1])
		}
	}, files)
}

// chainSrcWith edits the whole tool.json.
func chainSrcWith(t *testing.T, edit func(m map[string]any)) string { return chainSrcOf(t, edit, nil) }

func chainSrcOf(t *testing.T, edit func(m map[string]any), files map[string]string) string {
	all := map[string]string{"steps/round.R": roundR, "steps/compare.sh": compareSh, "steps/reference.txt": "2\n", "steps/tolerance.txt": "0.5\n",
		"steps/other.txt": "7.5\n", "steps/beyond.txt": "9\n"}
	for k, v := range files {
		all[k] = v
	}
	return toolSrc(t, func(m map[string]any) {
		fit := m["members"].([]map[string]any)[1]
		fit["steps"] = []map[string]any{
			{"id": "round", "file": "steps/round.R", "hole": "in", "output": "rounded.out", "rationale": "the decimals differ per machine",
				"counter": []map[string]any{{"name": "other", "file": "steps/other.txt"}}},
			{"id": "within", "file": "steps/compare.sh", "hole": "candidate", "output": "verdict.txt", "image": compareImg, "command": "sh\n<command-file>",
				"inputs":  []string{"steps/reference.txt", "steps/tolerance.txt"},
				"counter": []map[string]any{{"name": "beyond", "file": "steps/beyond.txt"}}},
		}
		edit(m)
	}, all)
}

func compareRun(r *runner, candidate, verdict string) string {
	return r.run("sh compare.sh", map[string]string{"compare.sh": compareSh, "reference.txt": "2\n", "tolerance.txt": "0.5\n", "candidate": candidate},
		map[string]string{"ref/fit/verdict.txt": verdict})
}

// chainRuns measures chainSrc: referenceRuns, and fit's own steps after its tool-wide normaliser.
func chainRuns(r *runner) ReferenceRuns {
	runs := referenceRuns(r)
	runs.ByMember["fit.round"] = r.run("Rscript round.R", map[string]string{"round.R": roundR, "in": "1.5\n"}, map[string]string{"ref/fit/rounded.out": "2\n"})
	runs.ByMember["fit.within"] = compareRun(r, "2\n", "within\n")
	runs.ByMember["fit.round/other"] = r.run("Rscript round.R", map[string]string{"round.R": roundR, "in": "7.5\n"}, map[string]string{"ref/other/rounded.out": "8\n"})
	runs.ByMember["fit.within/beyond"] = r.run("sh compare.sh", map[string]string{"compare.sh": compareSh, "reference.txt": "2\n", "tolerance.txt": "0.5\n", "candidate": "9\n"},
		map[string]string{"ref/beyond/verdict.txt": "outside\n"})
	return runs
}

// The tool-wide normaliser defines what the tool's output is; a member's own steps are written against
// that, so they come after it. The reference is what the last step writes.
func TestToolRay_ToolWideNormaliserRunsBeforeTheMembersOwn(t *testing.T) {
	r := newRunner(t)
	runs := chainRuns(r)
	p, rev, err := BuildTool(filepath.Join(t.TempDir(), "jam-r"), testVersion, chainSrc(t, nil, nil), runs, newKey(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if probs := append(rev.ToolProblems(), p.Verify()...); len(probs) > 0 {
		t.Fatalf("problems: %v", probs)
	}
	call, err := rev.MemberInvocation("fit")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"fit|Rscript fit.R||fit.out|" + testToolImage,
		"fit.fences|Rscript fences.R output normalized.out|output|normalized.out|" + testToolImage,
		"fit.round|Rscript round.R in rounded.out|in|rounded.out|" + testToolImage,
		"fit.within|sh compare.sh candidate verdict.txt|candidate|verdict.txt|" + compareImg,
	}
	var got []string
	for _, s := range call.Steps {
		got = append(got, strings.Join([]string{s.ID, strings.Join(s.Argv, " "), s.Hole, s.Output, s.Image}, "|"))
		if _, staged := s.Inputs[s.Hole]; staged {
			t.Errorf("%s: the hole %s is among the package's files", s.ID, s.Hole)
		}
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("fit runs\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if in := call.Steps[3].Inputs; len(in) != 3 || in["tolerance.txt"] != core.HashBytes([]byte("0.5\n")) || in["reference.txt"] != core.HashBytes([]byte("2\n")) {
		t.Errorf("the comparator's files: %v", in)
	}
	if call.Output != "fit.out" || len(call.Inputs) != 2 {
		t.Errorf("the run itself: %+v", call)
	}
	spec, err := rev.Spectrum()
	if err != nil {
		t.Fatal(err)
	}
	ref := map[string]string{}
	for _, m := range spec.Members {
		ref[m.Name] = m.Output
	}
	if len(ref) != 2 || ref["fit"] != core.HashBytes([]byte("within\n")) || ref["lm"] != core.HashBytes([]byte("(Intercept) -17.58 speed 3.93\n")) {
		t.Errorf("references %v: want fit's verdict and lm's normalised output", ref)
	}
	invs, norm, err := rev.Invocations()
	if err != nil || norm != nil || len(invs) != 3 {
		t.Fatalf("invocations %+v, normaliser %+v (%v)", invs, norm, err)
	}
	for _, inv := range invs {
		if inv.Name != "fit" {
			continue
		}
		var then []string
		for _, n := range inv.Then {
			then = append(then, strings.Join([]string{n.ID, strings.Join(n.Argv, " "), n.Hole, n.Output, n.Image}, "|"))
		}
		if strings.Join(then, "\n") != strings.Join(want[1:], "\n") || len(inv.Then[2].Inputs) != 2 {
			t.Errorf("Invocations disagrees: %+v", inv.Then)
		}
		if inv.Reference == nil || inv.Reference.Output != ref["fit"] || inv.Reference.Run != runs.ByMember["fit.within"] {
			t.Errorf("reference %+v, want the comparator's run", inv.Reference)
		}
	}
	cov, err := rev.Coverage(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cov {
		if c.Key == "URS-1" && strings.Join(c.By, ",") != "lm,fit" {
			t.Errorf("URS-1 is verified by %v, want the members, not their further steps", c.By)
		}
	}
}

// The tool-wide normaliser is one potential, whatever member it follows, and the same one an older
// revision has as a step with a hole. A claim about it holds for all of them.
func TestToolWideNormalizer_IsOnePotential(t *testing.T) {
	_, rev, err := BuildTool(filepath.Join(t.TempDir(), "jam-r"), testVersion, toolSrc(t, nil, nil), referenceRuns(newRunner(t)), newKey(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := rev.ToolWideNormalizer()
	if err != nil {
		t.Fatal(err)
	}
	ray, _ := rev.Ray()
	for _, m := range []string{"lm", "fit", "rng"} {
		if id, _ := ray.FotonID(ToolStepID(m, "fences"), nil, nil); id != got || got == "" {
			t.Errorf("after %s: %s, want %s", m, id, got)
		}
	}
	if id, _ := olderRay().FotonID("fences", nil, nil); id != got {
		t.Errorf("as a step with a hole: %s, want %s", id, got)
	}
	_, rev, err = BuildTool(filepath.Join(t.TempDir(), "jam-r"), testVersion, toolSrc(t, func(m map[string]any) { delete(m, "normalizer") }, nil),
		withoutSteps(referenceRuns(newRunner(t))), newKey(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := rev.ToolWideNormalizer(); got != "" || err != nil {
		t.Errorf("without a normaliser: %q (%v)", got, err)
	}
}

func withoutSteps(runs ReferenceRuns) ReferenceRuns {
	for k := range runs.ByMember {
		if strings.Contains(k, ".") {
			delete(runs.ByMember, k)
		}
	}
	return runs
}

// Two members that write the same bytes can share the run of the normaliser after them.
func TestBuildTool_TwoMembersShareANormaliserRun(t *testing.T) {
	r := newRunner(t)
	runs := referenceRuns(r)
	runs.ByMember["lm"] = r.run("Rscript lm.R", map[string]string{"lm.R": lmR}, map[string]string{"ref/lm/lm.out": "1.5\ntime 0.2\n"})
	runs.ByMember["lm.fences"] = runs.ByMember["fit.fences"]
	_, rev, err := BuildTool(filepath.Join(t.TempDir(), "jam-r"), testVersion, toolSrc(t, nil, nil), runs, newKey(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	invs, _, err := rev.Invocations()
	if err != nil {
		t.Fatal(err)
	}
	for _, inv := range invs {
		if inv.Name != "rng" && (inv.Reference == nil || inv.Reference.Run != runs.ByMember["fit.fences"]) {
			t.Errorf("%s: reference %+v", inv.Name, inv.Reference)
		}
	}
	if recs, err := rev.ReferenceRecords(); err != nil || len(recs) != 5 {
		t.Errorf("%d records (%v), want the shared run once", len(recs), err)
	}
}

func TestBuildTool_RefusesMemberSteps(t *testing.T) {
	step := func(i int, k string, v any) func(map[string]any) {
		return func(fit map[string]any) { fit["steps"].([]map[string]any)[i][k] = v }
	}
	for _, c := range []struct {
		name string
		edit func(fit map[string]any)
		want string
	}{
		{"no hole", step(0, "hole", ""), "member fit: step round needs id, file, hole and output"},
		{"an id that is a path", step(0, "id", "../round"), `id "../round" may have only`},
		{"two steps of one id", step(1, "id", "round"), `member fit has the step "round" twice`},
		{"the tool-wide normaliser's id", step(1, "id", "fences"), `member fit has the step "fences" twice`},
		{"an id that is a member", func(fit map[string]any) { fit["name"] = "lm.fences" }, "member lm: the id lm.fences of its step fences is taken"},
		{"an image by tag", step(1, "image", "oci://docker.io/library/busybox:1"), "step within image"},
		{"an image without a command", step(1, "command", ""), "step within command does not name <command-file>"},
		{"the candidate over the reference", step(1, "hole", "reference.txt"), `step within has two files named "reference.txt"`},
		{"the verdict over the candidate", step(1, "output", "candidate"), `step within has two files named "candidate"`},
		{"a colon in what the next step reads", step(0, "output", "a:b"), `step within cannot read the output "a:b"`},
		{"a file that is not there", step(1, "inputs", []string{"steps/gone.txt"}), "member fit: step within: open"},
		{"an unknown field", step(1, "tolerance", 0.5), `unknown field "tolerance"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, _, err := BuildTool(filepath.Join(t.TempDir(), "jam-r"), testVersion, chainSrc(t, c.edit, nil), chainRuns(newRunner(t)), newKey(t), Options{})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want a refusal with %q, got %v", c.want, err)
			}
		})
	}
}

// The spectrum compares only the last output. Every run before it must be there and be read by the
// next, or a comparator that was given the reference twice would qualify anything.
func TestBuildTool_RefusesReferenceRunsThatDoNotFollow(t *testing.T) {
	for _, c := range []struct {
		name string
		edit func(r *runner, by map[string]string)
		want string
	}{
		{"no run of a step", func(r *runner, by map[string]string) { delete(by, "fit.round") }, "member fit has no reference run of fit.round"},
		{"a counter-case half measured", func(r *runner, by map[string]string) { delete(by, "rng.fences") }, "member rng has no reference run of rng.fences"},
		{"a run for no step", func(r *runner, by map[string]string) { by["lm.round"] = by["fit.round"] }, `names "lm.round"`},
		{"the reference given twice", func(r *runner, by map[string]string) {
			by["fit.round"] = r.run("Rscript round.R", map[string]string{"round.R": roundR, "in": "1.5\n"}, map[string]string{"ref/fit/rounded.out": "9\n"})
		}, "read sha256:53c234e5e8472b6a… as candidate, not the output of fit.round"},
		{"another tolerance", func(r *runner, by map[string]string) {
			by["fit.within"] = r.run("sh compare.sh", map[string]string{"compare.sh": compareSh, "reference.txt": "2\n", "tolerance.txt": "100\n", "candidate": "2\n"},
				map[string]string{"ref/fit/verdict.txt": "within\n"})
		}, "as tolerance.txt, not the package's file"},
		{"another script", func(r *runner, by map[string]string) {
			by["fit.round"] = r.run("Rscript round.R", map[string]string{"round.R": "other", "in": "1.5\n"}, map[string]string{"ref/fit/rounded.out": "2\n"})
		}, "not the package's file"},
		{"a file left out", func(r *runner, by map[string]string) {
			by["fit.within"] = r.run("sh compare.sh", map[string]string{"compare.sh": compareSh, "reference.txt": "2\n", "candidate": "2\n"},
				map[string]string{"ref/fit/verdict.txt": "within\n"})
		}, "read nothing as tolerance.txt"},
		{"the normaliser skipped", func(r *runner, by map[string]string) {
			by["fit.round"] = r.run("Rscript round.R", map[string]string{"round.R": roundR, "in": "1.5\ntime 0.2\n"}, map[string]string{"ref/fit/rounded.out": "2\n"})
		}, "as in, not the output of fit.fences"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRunner(t)
			runs := chainRuns(r)
			c.edit(r, runs.ByMember)
			dir := filepath.Join(t.TempDir(), "jam-r")
			_, _, err := BuildTool(dir, testVersion, chainSrc(t, nil, nil), runs, newKey(t), Options{})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want a refusal with %q, got %v", c.want, err)
			}
		})
	}
}

// A candidate's runs are checked as the reference runs are.
func TestChainProblems_OfACandidate(t *testing.T) {
	_, rev, err := BuildTool(filepath.Join(t.TempDir(), "jam-r"), testVersion, chainSrc(t, nil, nil), chainRuns(newRunner(t)), newKey(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	c := newRunner(t)
	good := []string{
		c.run("fit", map[string]string{"work/fit.R": fitR, "work/data.csv": dataCSV}, map[string]string{"c/fit.out": "1.6\ntime 9\n"}),
		c.run("fences", map[string]string{"fences.R": fencesR, "output": "1.6\ntime 9\n"}, map[string]string{"c/normalized.out": "1.6\n"}),
		c.run("round", map[string]string{"round.R": roundR, "in": "1.6\n"}, map[string]string{"c/rounded.out": "2\n"}),
		compareRun(c, "2\n", "within\n"),
	}
	// What this check is for: fit gives another result, and the comparator is given the reference.
	far := c.run("fit", map[string]string{"fit.R": fitR, "data.csv": dataCSV}, map[string]string{"d/fit.out": "77\ntime 9\n"})
	reg, err := pregistry.Open(c.registry())
	if err != nil {
		t.Fatal(err)
	}
	if probs := rev.ChainProblems(reg, "fit", good); len(probs) > 0 {
		t.Errorf("a true chain: %v", probs)
	}
	for _, x := range []struct {
		name, member string
		runs         []string
		want         string
	}{
		{"another first run", "fit", append([]string{far}, good[1:]...), "as output, not the output of fit "},
		{"only the last run", "fit", good[3:], "member fit has 4 steps, got 1 runs"},
		{"an unknown run", "fit", append([]string{"sha256:" + strings.Repeat("0", 64)}, good[1:]...), "is not in the registry"},
		{"another member's output", "lm", good[:2], "read nothing as lm.R"},
		{"no member", "fit.round", good, `no member "fit.round"`},
	} {
		if probs := rev.ChainProblems(reg, x.member, x.runs); !strings.Contains(strings.Join(probs, "; "), x.want) {
			t.Errorf("%s: want %q, got %v", x.name, x.want, probs)
		}
	}
}

// olderRay is toolSrc's ray as it was before members had further steps: one normaliser beside them,
// with a hole for the output.
func olderRay() *ktonpkg.Ray {
	pinned := func(file, body, variable string) ktonpkg.Input {
		return ktonpkg.Input{Slot: file, Path: file, Hash: core.HashBytes([]byte(body)), Variable: variable}
	}
	step := func(id, args, out string, in ...ktonpkg.Input) ktonpkg.Step {
		return ktonpkg.Step{ID: id, Protocol: ktonpkg.Protocol{Image: testToolImage, Command: &ktonpkg.Command{Args: "Rscript\n<command-file>" + args}},
			Inputs: in, Outputs: []string{out}}
	}
	return &ktonpkg.Ray{Name: "jam-r", Steps: []ktonpkg.Step{
		step("lm", "", "lm.out", pinned("lm.R", lmR, "command-file")),
		step("fit", "", "fit.out", pinned("fit.R", fitR, "command-file"), pinned("data.csv", dataCSV, "")),
		step("rng", "", "rng.out", pinned("rng.R", rngR, "command-file")),
		step("fences", "\noutput\nnormalized.out", "normalized.out", pinned("fences.R", fencesR, "command-file"),
			ktonpkg.Input{Slot: "output", From: ktonpkg.FromHole + "output"}),
	}, Holes: []ktonpkg.Hole{{Name: "output", Step: "fences", Slot: "output", Type: ktonpkg.HoleFile, Required: true}}}
}

// olderTool is a tool revision as BuildTool made it before members had further steps: the spectrum
// names the normaliser, and each reference is the output of the member's run. It returns the runs.
func olderTool(t *testing.T, r *runner, key ed25519.PrivateKey) (*Revision, map[string]string) {
	t.Helper()
	return olderToolWith(t, r, key, "")
}

// olderToolWith has model as the model of every member.
func olderToolWith(t *testing.T, r *runner, key ed25519.PrivateKey, model string) (*Revision, map[string]string) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	runs := ReferenceRuns{Registry: r.registry(), Root: r.root(), ByMember: map[string]string{
		"lm":  r.run("Rscript lm.R", map[string]string{"lm.R": lmR}, map[string]string{"ref/lm/lm.out": "(Intercept) -17.58 speed 3.93\n"}),
		"fit": r.run("Rscript fit.R", map[string]string{"fit.R": fitR, "data.csv": dataCSV}, map[string]string{"ref/fit/fit.out": "1.5\n"}),
		"rng": r.run("Rscript rng.R", map[string]string{"rng.R": rngR}, map[string]string{"ref/rng/rng.out": "0.2875775\n"}),
	}}
	p, err := Create(filepath.Join(t.TempDir(), "jam-r"), "jam-r", key, Options{})
	must(err)
	rev, err := p.NewRevision("v1")
	must(err)
	must(rev.SetProfile(ProfileTool))
	ray, bodies := olderRay(), map[string]string{}
	for _, b := range []string{lmR, fitR, dataCSV, rngR, fencesR} {
		bodies[core.HashBytes([]byte(b))] = b
	}
	_, err = rev.AddRay(ray, func(h string) ([]byte, error) { return []byte(bodies[h]), nil }, nil)
	must(err)
	reg, err := pregistry.Open(r.registry())
	must(err)
	f, err := ray.Foton("fences", nil, nil)
	must(err)
	spec := ktonpkg.Spectrum{Spectrum: "jam-r", Normalizer: f.Protocol.Ref}
	for _, m := range []string{"lm", "fit", "rng"} {
		run, err := loadRun(reg, pub(r.priv), runs, m, runs.ByMember[m], m+".out")
		must(err)
		_, err = rev.AddRun(run.env, run.pub, RunReference, map[string]any{"step": m, "member": m, "counter": m == "rng"}, run.outputs)
		must(err)
		if m != "rng" {
			spec.Members = append(spec.Members, ktonpkg.SpectrumMember{Name: m, Output: run.output, Model: model})
		}
	}
	must(addJSON(rev, RoleSpectrum, spec, nil))
	must(addJSON(rev, RoleTool, map[string]any{"programs": []string{"Rscript"}, "command": "Rscript\n<command-file>"}, nil))
	return rev, runs.ByMember
}

// A revision that names its normaliser in the spectrum reads as before: the member's reference is its
// run's output, and the normaliser stands beside the members.
func TestToolRevision_WithASpectrumNormalizerStillReads(t *testing.T) {
	rev, runs := olderTool(t, newRunner(t), newKey(t))
	if probs := rev.ToolProblems(); len(probs) > 0 {
		t.Errorf("ToolProblems: %v", probs)
	}
	spec, err := rev.Spectrum()
	if err != nil {
		t.Fatal(err)
	}
	invs, norm, err := rev.Invocations()
	if err != nil || len(invs) != 3 {
		t.Fatalf("invocations %+v (%v)", invs, err)
	}
	if norm == nil || norm.ID != "fences" || norm.Hole != "output" || len(norm.Inputs) != 0 {
		t.Errorf("normaliser %+v", norm)
	}
	for _, inv := range invs {
		if len(inv.Then) != 0 || inv.Reference == nil || inv.Reference.Run != runs[inv.Name] {
			t.Errorf("%s: %+v, reference %+v", inv.Name, inv, inv.Reference)
		}
	}
	if invs[1].Reference.Output != spec.Members[1].Output || spec.Members[1].Output != core.HashBytes([]byte("1.5\n")) {
		t.Errorf("fit's reference %+v, want its run's output", invs[1].Reference)
	}
	for _, name := range []string{"lm", "fences"} {
		if call, err := rev.MemberInvocation(name); err != nil || len(call.Steps) != 1 {
			t.Errorf("%s: %+v (%v)", name, call, err)
		}
	}
	if got, err := rev.ToolWideNormalizer(); got != "" || err != nil {
		t.Errorf("tool-wide normaliser %q (%v)", got, err)
	}
}

// A revision need not come from BuildTool: ToolProblems finds the same faults when it is read.
func TestChainedReferenceProblems_OfARevisionFromElsewhere(t *testing.T) {
	r := newRunner(t)
	runs := chainRuns(r)
	_, rev, err := BuildTool(filepath.Join(t.TempDir(), "jam-r"), testVersion, chainSrc(t, nil, nil), runs, newKey(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	ray, err := rev.Ray()
	if err != nil {
		t.Fatal(err)
	}
	reg, err := pregistry.Open(r.registry())
	if err != nil {
		t.Fatal(err)
	}
	check := func(edit func(spec *ktonpkg.Spectrum, runOf map[string]string)) string {
		spec, err := rev.Spectrum()
		if err != nil {
			t.Fatal(err)
		}
		runOf := map[string]string{}
		for k, v := range runs.ByMember {
			runOf[k] = v
		}
		edit(spec, runOf)
		return strings.Join(chainedReferenceProblems(reg, ray, spec, runOf), "; ")
	}
	if got := check(func(*ktonpkg.Spectrum, map[string]string) {}); got != "" {
		t.Errorf("as built: %s", got)
	}
	for _, c := range []struct {
		name string
		edit func(spec *ktonpkg.Spectrum, runOf map[string]string)
		want string
	}{
		{"the run's output as the reference", func(spec *ktonpkg.Spectrum, _ map[string]string) {
			spec.Members[1].Output = core.HashBytes([]byte("1.5\ntime 0.2\n"))
		}, "is not what its last step fit.within wrote"},
		{"a step without a run", func(_ *ktonpkg.Spectrum, runOf map[string]string) { delete(runOf, "fit.round") }, "member fit has no reference run of fit.round"},
		{"a member without any", func(_ *ktonpkg.Spectrum, runOf map[string]string) { delete(runOf, "lm"); delete(runOf, "lm.fences") }, "member lm has no reference run of lm, lm.fences"},
	} {
		if got := check(c.edit); got != "" && strings.Contains(got, c.want) {
			continue
		} else {
			t.Errorf("%s: want %q, got %q", c.name, c.want, got)
		}
	}
	if got := check(func(_ *ktonpkg.Spectrum, runOf map[string]string) { delete(runOf, "rng"); delete(runOf, "rng.fences") }); got != "" {
		t.Errorf("a counter-case that was not measured: %s", got)
	}
}

func TestMemberChains_OnlyOneAfterAnother(t *testing.T) {
	step := func(id string, from ...string) ktonpkg.Step {
		st := ktonpkg.Step{ID: id, Outputs: []string{"out"}}
		for _, f := range from {
			st.Inputs = append(st.Inputs, ktonpkg.Input{Slot: f, From: ktonpkg.FromUpstream + f + ":out"})
		}
		return st
	}
	for _, c := range []struct {
		name  string
		steps []ktonpkg.Step
		want  string
	}{
		{"two after one", []ktonpkg.Step{step("a"), step("b", "a"), step("c", "a")}, "steps b and c both follow a"},
		{"one after two", []ktonpkg.Step{step("a"), step("b"), step("c", "a", "b")}, "step c reads 2 other steps"},
	} {
		if _, probs := memberChains(&ktonpkg.Ray{Steps: c.steps}); len(probs) != 1 || !strings.Contains(probs[0], c.want) {
			t.Errorf("%s: want %q, got %v", c.name, c.want, probs)
		}
	}
	got, probs := memberChains(&ktonpkg.Ray{Steps: []ktonpkg.Step{step("c", "b"), step("a"), step("b", "a"), step("d")}})
	if len(probs) != 0 || len(got) != 2 || len(got["a"]) != 3 || got["a"][2].ID != "c" || len(got["d"]) != 1 {
		t.Errorf("%v (%v)", got, probs)
	}
}

// Two members can give their steps the same id in the ray: a.b with the step c, and a with b.c.
func TestStepProblems_AcrossMembers(t *testing.T) {
	n := func(id string) []ToolNormalizer {
		return []ToolNormalizer{{ID: id, File: "f.sh", Hole: "in", Output: "out"}}
	}
	s := &ToolSource{Members: []ToolMember{{Name: "a.b", Output: "o", Steps: n("c")}, {Name: "a", Output: "o", Steps: n("b.c")}}}
	probs := s.stepProblems(map[string]bool{"a.b": true, "a": true})
	if len(probs) != 1 || !strings.Contains(probs[0], "member a: the id a.b.c of its step b.c is taken") {
		t.Errorf("%v", probs)
	}
}

// The spectrum's id covers each member's ray: with another tolerance the verdict is the same bytes, and
// the tool class is another.
func TestSpectrum_TheModelIsTheMembersRay(t *testing.T) {
	type built struct {
		class string
		model map[string]string
		out   map[string]string
		rev   *Revision
	}
	build := func(tolerance string, edit func(fit map[string]any)) built {
		t.Helper()
		r := newRunner(t)
		runs := chainRuns(r)
		runs.ByMember["fit.within"] = r.run("sh compare.sh", map[string]string{"compare.sh": compareSh, "reference.txt": "2\n", "tolerance.txt": tolerance, "candidate": "2\n"},
			map[string]string{"ref/fit/verdict.txt": "within\n"})
		runs.ByMember["fit.within/beyond"] = r.run("sh compare.sh", map[string]string{"compare.sh": compareSh, "reference.txt": "2\n", "tolerance.txt": tolerance, "candidate": "9\n"},
			map[string]string{"ref/beyond/verdict.txt": "outside\n"})
		src := chainSrc(t, edit, map[string]string{"steps/tolerance.txt": tolerance})
		for _, k := range []string{"fit", "fit.fences", "fit.round", "fit.within", "fit.round/other", "fit.within/beyond"} {
			if edit != nil { // the edit below renames the member and its steps
				runs.ByMember["mean"+strings.NewReplacer("fit", "", "round", "r", "within", "w").Replace(k)] = runs.ByMember[k]
				delete(runs.ByMember, k)
			}
		}
		_, rev, err := BuildTool(filepath.Join(t.TempDir(), "jam-r"), testVersion, src, runs, newKey(t), Options{})
		if err != nil {
			t.Fatal(err)
		}
		spec, err := rev.Spectrum()
		if err != nil {
			t.Fatal(err)
		}
		b := built{model: map[string]string{}, out: map[string]string{}, rev: rev}
		if b.class, err = spec.ID(); err != nil {
			t.Fatal(err)
		}
		for _, m := range spec.Members {
			b.model[m.Name], b.out[m.Name] = m.Model, m.Output
			if id, err := rev.MemberRayID(m.Name); err != nil || id != m.Model || !ktonpkg.IsContentHash(id) {
				t.Errorf("%s: MemberRayID %s (%v), the spectrum says %s", m.Name, id, err, m.Model)
			}
		}
		return b
	}
	a, again, wide := build("0.5\n", nil), build("0.5\n", nil), build("5\n", nil)
	if a.class != again.class {
		t.Errorf("the same source gives two classes: %s, %s", a.class, again.class)
	}
	if a.out["fit"] != wide.out["fit"] || a.model["fit"] == wide.model["fit"] || a.class == wide.class {
		t.Errorf("another tolerance: outputs %s %s, rays %s %s, classes %s %s", a.out["fit"], wide.out["fit"], a.model["fit"], wide.model["fit"], a.class, wide.class)
	}
	if a.model["lm"] != wide.model["lm"] || a.model["lm"] == a.model["fit"] {
		t.Errorf("lm's ray: %s and %s, fit's %s", a.model["lm"], wide.model["lm"], a.model["fit"])
	}
	// Names are local to a package; they do not make it another ray.
	named := build("0.5\n", func(fit map[string]any) {
		fit["name"] = "mean"
		fit["steps"].([]map[string]any)[0]["id"] = "r"
		fit["steps"].([]map[string]any)[1]["id"] = "w"
		fit["steps"].([]map[string]any)[0]["rationale"] = "other words"
	})
	if named.model["mean"] != a.model["fit"] {
		t.Errorf("the same ray under other names: %s, want %s", named.model["mean"], a.model["fit"])
	}
	if _, err := a.rev.MemberRayID("fit.round"); err == nil {
		t.Error("a step that follows a member has a member ray id")
	}
}

// A spectrum that names another ray than the package holds is found; a model that is only a name, as an
// older spectrum may have it, is left alone.
func TestToolProblems_TheModelMustBeTheRay(t *testing.T) {
	for _, c := range []struct{ model, want string }{
		{"sha256:" + strings.Repeat("0", 64), "member lm: the spectrum says its ray is"},
		{"cars", ""},
		{"", ""},
	} {
		rev, _ := olderToolWith(t, newRunner(t), newKey(t), c.model)
		got := strings.Join(rev.ToolProblems(), "; ")
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("model %q: want %q, got %q", c.model, c.want, got)
		}
	}
}

// Every step counts for the member's ray, and so does their order.
func TestMemberRayID_CoversEveryStep(t *testing.T) {
	_, rev, err := BuildTool(filepath.Join(t.TempDir(), "jam-r"), testVersion, chainSrc(t, nil, nil), chainRuns(newRunner(t)), newKey(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{}
	check := func(what string, edit func(ray *ktonpkg.Ray)) {
		ray, err := rev.Ray()
		if err != nil {
			t.Fatal(err)
		}
		edit(ray)
		id, err := memberRayID(ray, "fit")
		if err != nil {
			t.Fatal(err)
		}
		if other, ok := seen[id]; ok {
			t.Errorf("%s: the same id as %s", what, other)
		}
		seen[id] = what
	}
	check("as built", func(*ktonpkg.Ray) {})
	for _, step := range []string{"fit", "fit.fences", "fit.round", "fit.within"} {
		check("another file in "+step, func(ray *ktonpkg.Ray) {
			for i, in := range ray.Step(step).Inputs {
				if in.Pinned() {
					ray.Step(step).Inputs[i].Hash = core.HashBytes([]byte("other"))
					return
				}
			}
		})
	}
	check("fences and round exchanged", func(ray *ktonpkg.Ray) {
		a, b := ray.Step("fit.fences"), ray.Step("fit.round")
		ida, idb := a.ID, b.ID
		in := func(st *ktonpkg.Step) *ktonpkg.Input {
			for i := range st.Inputs {
				if !st.Inputs[i].Pinned() {
					return &st.Inputs[i]
				}
			}
			return nil
		}
		in(a).From, in(b).From = in(b).From, in(a).From
		*a, *b = *b, *a
		a.ID, b.ID = ida, idb
		in(a).From, in(b).From = in(b).From, in(a).From
	})
}

// Two different files of one name in a run: which of them the step used, its record does not say
// (kton-review on #33). It need not be meant; an old copy in the work folder is enough.
func TestChainProblems_TwoFilesOfOneName(t *testing.T) {
	r := newRunner(t)
	runs := chainRuns(r)
	_, rev, err := BuildTool(filepath.Join(t.TempDir(), "jam-r"), testVersion, chainSrc(t, nil, nil), runs, newKey(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	compare := func(r *runner, files, outputs map[string]string) string {
		in := map[string]string{"compare.sh": compareSh, "reference.txt": "2\n", "tolerance.txt": "0.5\n"}
		for k, v := range files {
			in[k] = v
		}
		return r.run("sh compare.sh", in, outputs)
	}
	within := map[string]string{"ref/fit/verdict.txt": "within\n"}
	c := newRunner(t)
	first := []string{
		c.run("fit", map[string]string{"fit.R": fitR, "data.csv": dataCSV}, map[string]string{"c/fit.out": "77\n"}),
		c.run("fences", map[string]string{"fences.R": fencesR, "output": "77\n"}, map[string]string{"c/normalized.out": "77\n"}),
		c.run("round", map[string]string{"round.R": roundR, "in": "77\n"}, map[string]string{"c/rounded.out": "77\n"}),
	}
	for _, x := range []struct {
		name           string
		files, outputs map[string]string
		want           string
	}{
		{"the reference before the candidate", map[string]string{"a/candidate": "2\n", "z/candidate": "77\n"}, within, "read two different files named candidate"},
		{"the reference after it", map[string]string{"a/candidate": "77\n", "z/candidate": "2\n"}, within, "read two different files named candidate"},
		{"a second tolerance", map[string]string{"candidate": "77\n", "a/tolerance.txt": "1000\n"}, within, "read two different files named tolerance.txt"},
		{"two verdicts", map[string]string{"candidate": "77\n"}, map[string]string{"a/verdict.txt": "outside\n", "ref/fit/verdict.txt": "within\n"}, "wrote two different files named verdict.txt"},
		{"the same bytes twice", map[string]string{"a/candidate": "77\n", "z/candidate": "77\n"}, within, ""},
		{"two files the step does not name", map[string]string{"candidate": "77\n", "a/notes": "x", "b/notes": "y"}, within, ""},
	} {
		id := compare(c, x.files, x.outputs)
		reg, err := pregistry.Open(c.registry())
		if err != nil {
			t.Fatal(err)
		}
		got := strings.Join(rev.ChainProblems(reg, "fit", append(first[:3:3], id)), "; ")
		if (x.want == "") != (got == "") || !strings.Contains(got, x.want) {
			t.Errorf("%s: want %q, got %q", x.name, x.want, got)
		}
	}
	// A package is not built on such a reference run either.
	for _, files := range []map[string]string{{"a/candidate": "2\n", "b/candidate": "999\n"}, {"a/candidate": "999\n", "b/candidate": "2\n"}} {
		runs.ByMember["fit.within"] = compare(r, files, within)
		_, _, err := BuildTool(filepath.Join(t.TempDir(), "jam-r"), testVersion, chainSrc(t, nil, nil), runs, newKey(t), Options{})
		if err == nil || !strings.Contains(err.Error(), "read two different files named candidate") {
			t.Errorf("built on %v: %v", files, err)
		}
	}
}
