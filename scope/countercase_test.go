package scope

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitmick/ktonpkg"
	"kton.dev/plankton/core"
	pregistry "kton.dev/plankton/registry"
)

func compareOn(r *runner, tolerance, candidate, verdict string) string {
	return r.run("sh compare.sh", map[string]string{"compare.sh": compareSh, "reference.txt": "2\n", "tolerance.txt": tolerance, "candidate": candidate},
		map[string]string{"ref/case/verdict.txt": verdict})
}

// What the package says about its counter-cases is what a backend needs to run them again.
func TestCounterCases_FromThePackage(t *testing.T) {
	runs := chainRuns(newRunner(t))
	p, rev, err := BuildTool(filepath.Join(t.TempDir(), "jam-r"), testVersion, chainSrc(t, nil, nil), runs, newKey(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if probs := append(rev.ToolProblems(), p.Verify()...); len(probs) > 0 {
		t.Fatalf("problems: %v", probs)
	}
	cases, err := rev.CounterCases()
	if err != nil || len(cases) != 3 {
		t.Fatalf("%+v (%v)", cases, err)
	}
	ray, err := rev.Ray()
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []struct{ step, name, member, of, file, output, hole string }{
		{"fit.round", "other", "fit", "", "7.5\n", "8\n", "in"},
		{"fit.within", "beyond", "fit", "", "9\n", "outside\n", "candidate"},
		{"lm.fences", "changed", "lm", "lm", changedLm, "(Intercept) -17.59 speed 3.93\n", "output"},
	} {
		c := cases[i]
		id, _ := ray.FotonID(want.step, nil, nil)
		if c.Step != want.step || c.Name != want.name || c.Member != want.member || c.Of != want.of || c.Potential != id || c.Call.ID != want.step || c.Call.Hole != want.hole ||
			c.File != core.HashBytes([]byte(want.file)) || c.Reference.Output != core.HashBytes([]byte(want.output)) || c.Reference.Run != runs.ByMember[CounterRunID(want.step, want.name)] {
			t.Errorf("%+v, want %+v", c, want)
		}
		if b, err := p.Blob(c.File); err != nil || string(b) != want.file {
			t.Errorf("%s: file %q (%v)", c.Step, b, err)
		}
	}
	// They are neither members nor reference runs: fit stays a member, and its runs are its own.
	invs, _, err := rev.Invocations()
	if err != nil || len(invs) != 3 || invs[1].Kind != "member" || len(invs[1].Then) != 3 {
		t.Errorf("invocations %+v (%v)", invs, err)
	}
}

// Another counter-case tests the same class of tools better; it does not make another class.
func TestCounterCases_AreNotInTheSpectrumID(t *testing.T) {
	id := func(file string) string {
		r := newRunner(t)
		runs := chainRuns(r)
		runs.ByMember["fit.within/beyond"] = compareOn(r, "0.5\n", file, "outside\n")
		_, rev, err := BuildTool(filepath.Join(t.TempDir(), "jam-r"), testVersion, chainSrc(t, nil, map[string]string{"steps/beyond.txt": file}), runs, newKey(t), Options{})
		if err != nil {
			t.Fatal(err)
		}
		spec, err := rev.Spectrum()
		if err != nil {
			t.Fatal(err)
		}
		id, err := spec.ID()
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	if a, b := id("9\n"), id("12\n"); a != b {
		t.Errorf("another counter-case gives another class: %s, %s", a, b)
	}
}

func TestBuildTool_RefusesCounterCases(t *testing.T) {
	// the cases of fit's comparator, or the tool-wide normaliser's
	within := func(c ...map[string]any) func(m map[string]any) {
		return func(m map[string]any) {
			m["members"].([]map[string]any)[1]["steps"].([]map[string]any)[1]["counter"] = c
		}
	}
	wide := func(c ...map[string]any) func(m map[string]any) {
		return func(m map[string]any) { m["normalizer"].(map[string]any)["counter"] = c }
	}
	same := func(r *runner, runs *ReferenceRuns) {}
	for _, x := range []struct {
		name string
		edit func(m map[string]any)
		runs func(r *runner, runs *ReferenceRuns)
		want string
	}{
		{"a comparator without", within(), same, "member fit: step within has no counter-case"},
		{"a tool-wide normaliser without", wide(), same, "normalizer has no counter-case"},
		{"which member is not said", wide(map[string]any{"name": "changed", "file": "normalizer/changed.txt"}), same, `of "" is no member of the spectrum`},
		{"of a counter-case member", wide(map[string]any{"name": "changed", "file": "normalizer/changed.txt", "of": "rng"}), same, `of "rng" is no member of the spectrum`},
		{"of at a member's own step", within(map[string]any{"name": "beyond", "file": "steps/beyond.txt", "of": "fit"}), same, "only the tool-wide normaliser's say of"},
		{"no name", within(map[string]any{"file": "steps/beyond.txt"}), same, `counter-case name "" may have only`},
		{"no file", within(map[string]any{"name": "beyond"}), same, "counter-case beyond needs a file"},
		{"a file that is not there", within(map[string]any{"name": "beyond", "file": "steps/nothing.txt"}), same, "nothing.txt"},
		{"one name twice", within(map[string]any{"name": "beyond", "file": "steps/beyond.txt"}, map[string]any{"name": "beyond", "file": "steps/other.txt"}), same, "the counter-case id fit.within/beyond is taken"},
		{"at a member outside the spectrum", func(m map[string]any) {
			rng := m["members"].([]map[string]any)[2]
			rng["steps"] = m["members"].([]map[string]any)[1]["steps"]
		}, same, "member rng is not in the spectrum: its step round has no counter-cases"},
		{"not run", nil, func(_ *runner, runs *ReferenceRuns) { delete(runs.ByMember, "fit.within/beyond") }, "step fit.within has no run of its counter-case beyond (fit.within/beyond)"},
		{"a constant comparator", nil, func(r *runner, runs *ReferenceRuns) {
			runs.ByMember["fit.within/beyond"] = compareOn(r, "0.5\n", "9\n", "within\n")
		}, "step fit.within: counter-case beyond: the step writes the same as for member fit, so it does not tell them apart"},
		{"another member's output", wide(map[string]any{"name": "changed", "file": "normalizer/fit.txt", "of": "lm"}), func(r *runner, runs *ReferenceRuns) {
			runs.ByMember["lm.fences/changed"] = r.run("Rscript fences.R", map[string]string{"fences.R": fencesR, "output": "1.5\ntime 0.2\n"}, map[string]string{"ref/x/normalized.out": "1.5\n"})
		}, "its file is what the step reads for member fit, whose output differs anyway"},
		{"the output of a member outside the spectrum", wide(map[string]any{"name": "changed", "file": "normalizer/rng.txt", "of": "lm"}), func(r *runner, runs *ReferenceRuns) {
			runs.ByMember["lm.fences/changed"] = r.run("Rscript fences.R", map[string]string{"fences.R": fencesR, "output": "0.2875775\ntime 0.3\n"}, map[string]string{"ref/x/normalized.out": "0.2875775\n"})
		}, "its file is what the step reads for member rng, whose output differs anyway"},
		{"a normaliser that drops the number", nil, func(r *runner, runs *ReferenceRuns) {
			runs.ByMember["lm.fences/changed"] = r.run("Rscript fences.R", map[string]string{"fences.R": fencesR, "output": changedLm}, map[string]string{"ref/x/normalized.out": "(Intercept) -17.58 speed 3.93\n"})
		}, "step lm.fences: counter-case changed: the step writes the same as for member lm"},
		{"a stricter comparator", nil, func(r *runner, runs *ReferenceRuns) {
			runs.ByMember["fit.within/beyond"] = compareOn(r, "0\n", "9\n", "outside\n")
		}, "as tolerance.txt, not the package's file"},
		{"run on another file", nil, func(r *runner, runs *ReferenceRuns) {
			runs.ByMember["fit.within/beyond"] = compareOn(r, "0.5\n", "99\n", "outside\n")
		}, "as candidate, not the counter-case's file"},
		{"a run that failed", nil, func(r *runner, runs *ReferenceRuns) {
			runs.ByMember["fit.within/beyond"] = compareOn(r, "0.5\n", "9\n", "")
		}, "its run wrote an empty verdict.txt; a run that failed is no counter-case"},
		{"the member's own input", within(map[string]any{"name": "beyond", "file": "steps/reference.txt"}), func(r *runner, runs *ReferenceRuns) {
			runs.ByMember["fit.within/beyond"] = compareOn(r, "0.5\n", "2\n", "outside\n")
		}, "its file is what the step reads for member fit"},
	} {
		t.Run(x.name, func(t *testing.T) {
			r := newRunner(t)
			runs := chainRuns(r)
			x.runs(r, &runs)
			src := chainSrc(t, nil, nil)
			if x.edit != nil {
				src = chainSrcOf(t, x.edit, map[string]string{"normalizer/fit.txt": "1.5\ntime 0.2\n", "normalizer/rng.txt": "0.2875775\ntime 0.3\n"})
			}
			_, _, err := BuildTool(filepath.Join(t.TempDir(), "jam-r"), testVersion, src, runs, newKey(t), Options{})
			if err == nil || !strings.Contains(err.Error(), x.want) {
				t.Errorf("want %q, got %v", x.want, err)
			}
		})
	}
}

// A revision need not come from BuildTool: the same is found when it is read.
func TestCounterCaseProblems_OfARevisionFromElsewhere(t *testing.T) {
	_, rev, err := BuildTool(filepath.Join(t.TempDir(), "jam-r"), testVersion, chainSrc(t, nil, nil), chainRuns(newRunner(t)), newKey(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	ray, err := rev.Ray()
	if err != nil {
		t.Fatal(err)
	}
	spec, err := rev.Spectrum()
	if err != nil {
		t.Fatal(err)
	}
	reg, err := pregistry.Open(filepath.Join(rev.P.Dir, PlanktonDir))
	if err != nil {
		t.Fatal(err)
	}
	refs, err := rev.referenceRuns()
	if err != nil {
		t.Fatal(err)
	}
	runOf := map[string]string{}
	for _, r := range refs {
		runOf[str(r.Object["step"])] = r.ID
	}
	cases, err := rev.runsOf(RunCounterCase)
	if err != nil {
		t.Fatal(err)
	}
	check := func(ray *ktonpkg.Ray) string {
		return strings.Join(rev.counterCaseProblems(reg, ray, spec, runOf, cases), "; ")
	}
	if got := check(ray); got != "" {
		t.Errorf("as built: %s", got)
	}
	// Another step after lm's normaliser has none, and the normaliser's does not count for it.
	more := *ray
	extra := *ray.Step("fit.round")
	extra.ID, extra.Inputs = "lm.round", append([]ktonpkg.Input(nil), extra.Inputs...)
	for i, in := range extra.Inputs {
		if !in.Pinned() {
			extra.Inputs[i].From = ktonpkg.FromUpstream + "lm.fences:normalized.out"
		}
	}
	more.Steps = append(append([]ktonpkg.Step(nil), ray.Steps...), extra)
	if got := check(&more); got != "step lm.round has no counter-case" {
		t.Errorf("another step: %s", got)
	}
	// Without the tool-wide normaliser's own, the counter-cases of other steps do not count for it.
	var others []runClaim
	for _, c := range cases {
		if str(c.Object["case"]) != "changed" {
			others = append(others, c)
		}
	}
	if got := strings.Join(rev.counterCaseProblems(reg, ray, spec, runOf, others), "; "); len(others) != 2 ||
		got != "step fit.fences has no counter-case; step lm.fences has no counter-case" {
		t.Errorf("without the normaliser's: %s", got)
	}
	for _, c := range cases {
		if str(c.Object["case"]) != "beyond" {
			continue
		}
		for _, x := range []struct{ key, value, want string }{
			{"step", "rng.fences", `counter-case beyond is of "rng.fences", which follows no member of the spectrum`},
			{"step", "fit", `counter-case beyond is of "fit", which follows no member of the spectrum`},
			{"member", "lm", `names the member "lm", the step follows fit`},
			{"file", core.HashBytes([]byte("none")), "is not in the package"},
			{"case", "beyond", "counter-case beyond is there twice"},
		} {
			obj := map[string]any{}
			for k, v := range c.Object {
				obj[k] = v
			}
			obj[x.key] = x.value
			dir := filepath.Join(t.TempDir(), "copy")
			if err := os.CopyFS(dir, os.DirFS(rev.P.Dir)); err != nil {
				t.Fatal(err)
			}
			p, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			p.WithSigner(newKey(t), Options{})
			r, err := p.Revision(rev.Label)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := r.Claim(c.ID, PartOf, member(RoleRun, obj)); err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(r.ToolProblems(), "; "); !strings.Contains(got, x.want) {
				t.Errorf("%s %s: want %q, got %q", x.key, x.value, x.want, got)
			}
		}
	}
}

// Every run of a normaliser can write the same path: then the bytes lie under their hash.
func TestBuildTool_TakesAnOutputByItsHash(t *testing.T) {
	r := newRunner(t)
	runs := referenceRuns(r)
	body := "(Intercept) -17.59 speed 3.93\n"
	runs.ByMember["lm.fences/changed"] = r.run("Rscript fences.R", map[string]string{"fences.R": fencesR, "output": changedLm}, map[string]string{"ref/lm/normalized.out": body})
	build := func() error {
		_, _, err := BuildTool(filepath.Join(t.TempDir(), "jam-r"), testVersion, toolSrc(t, nil, nil), runs, newKey(t), Options{})
		return err
	}
	if err := build(); err == nil {
		t.Error("built with another run's bytes under the path")
	}
	lm := "(Intercept) -17.58 speed 3.93\n"
	if err := os.WriteFile(filepath.Join(r.root(), strings.TrimPrefix(core.HashBytes([]byte(lm)), "sha256:")), []byte(lm), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := build(); err != nil {
		t.Error(err)
	}
}
