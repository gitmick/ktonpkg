package scope

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kton.dev/plankton/core"
	"kton.dev/plankton/foton"
	pregistry "kton.dev/plankton/registry"
	"kton.dev/plankton/spectrum"
)

// testVersion and testSpectrum follow the naming rule (ktonpkg naming.go).
const (
	testVersion  = "4.4.1+nix.0123abc.r1"
	testVersion2 = "4.4.1+nix.0123abc.r2"
	testSpectrum = "com.example/jam-r-4.4.1/fixture-checks"
)

const testToolImage = "oci://registry.example.com/example/jam-r@sha256:" +
	"1111111111111111111111111111111111111111111111111111111111111111"

// runner signs runs into a plankton registry, with their outputs under root, as an executor would.
type runner struct {
	t    *testing.T
	dir  string
	priv ed25519.PrivateKey
	pub  string // path of the hex public key
}

func newRunner(t *testing.T) *runner {
	t.Helper()
	dir := t.TempDir()
	pub, priv, _ := ed25519.GenerateKey(nil)
	pf := filepath.Join(dir, "runner.pub")
	if err := os.WriteFile(pf, []byte(hex.EncodeToString(pub)), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"registry", "root"} {
		os.MkdirAll(filepath.Join(dir, d), 0o755)
	}
	return &runner{t: t, dir: dir, priv: priv, pub: pf}
}

func (r *runner) registry() string { return filepath.Join(r.dir, "registry") }
func (r *runner) root() string     { return filepath.Join(r.dir, "root") }

// run records one run: inputs and outputs by path, outputs written under root. Returns its id.
func (r *runner) run(cmd string, inputs, outputs map[string]string) string {
	r.t.Helper()
	spec := foton.Spec{Protocol: &foton.ProtocolSpec{Kind: "script", Descriptor: map[string]any{"cmd": cmd}}}
	// Sorted, so the same run is the same record: a map's order would change the signed bytes.
	for _, p := range sortedKeys(inputs) {
		spec.Inputs = append(spec.Inputs, foton.FileSpec{Path: p, Hash: core.HashBytes([]byte(inputs[p]))})
	}
	for _, p := range sortedKeys(outputs) {
		body := outputs[p]
		spec.Outputs = append(spec.Outputs, foton.FileSpec{Path: p, Hash: core.HashBytes([]byte(body))})
		f := filepath.Join(r.root(), filepath.FromSlash(p))
		os.MkdirAll(filepath.Dir(f), 0o755)
		if err := os.WriteFile(f, []byte(body), 0o644); err != nil {
			r.t.Fatal(err)
		}
	}
	return r.sign(spec)
}

func (r *runner) sign(spec foton.Spec) string {
	r.t.Helper()
	env, _, err := foton.SignWith(spec, r.priv)
	if err != nil {
		r.t.Fatal(err)
	}
	reg, err := pregistry.Open(r.registry())
	if err != nil {
		r.t.Fatal(err)
	}
	id, _, err := reg.Add(env)
	if err != nil {
		r.t.Fatal(err)
	}
	return id
}

// toolSrc writes a jam-r-like source: two members (one reading data), a counter-case, a normaliser,
// three requirements (URS-3 verified by nobody), improve defaults and a declared licence.
func toolSrc(t *testing.T, edit func(m map[string]any), files map[string]string) string {
	t.Helper()
	src := t.TempDir()
	manifest := map[string]any{
		"name": "com.example/jam-r", "spectrum": testSpectrum, "of": "R as set up for TQ", "image": testToolImage,
		"command": "Rscript\n<command-file>", "programs": []string{"Rscript"},
		"hidden": []map[string]string{{"name": "licence", "target": "/opt/tool/licence.lic"}},
		"members": []map[string]any{
			{"name": "lm", "file": "members/lm.R", "output": "lm.out", "verifies": []string{"URS-1"}},
			{"name": "fit", "file": "members/fit.R", "output": "fit.out", "inputs": []string{"members/data.csv"},
				"verifies": []string{"URS-1", "URS-4"}},
			{"name": "rng", "file": "members/rng.R", "output": "rng.out", "counter": true, "verifies": []string{"URS-2"}},
		},
		"normalizer": map[string]any{"id": "fences", "file": "normalizer/fences.R", "hole": "output",
			"output": "normalized.out", "rationale": "drops the timing lines",
			"counter": []map[string]any{{"name": "changed", "file": "normalizer/changed.txt", "of": "lm"}}},
		"docs":    []string{"requirements"},
		"improve": map[string]any{"instance": "jam-r 4.4", "runServer": "default", "toolType": "R", "command": "Rscript"},
	}
	if edit != nil {
		edit(manifest)
	}
	raw, _ := json.MarshalIndent(manifest, "", "  ")
	all := map[string]string{
		"tool.json":              string(raw),
		"members/lm.R":           lmR,
		"members/fit.R":          fitR,
		"members/data.csv":       dataCSV,
		"members/rng.R":          rngR,
		"normalizer/fences.R":    fencesR,
		"normalizer/changed.txt": changedLm,
		"requirements/URS-1.md":  "---\nkey: URS-1\n---\n# Linear models give R's coefficients\n",
		"requirements/URS-2.md":  "---\nkey: URS-2\n---\n# Random numbers are not reproducible without a seed\n",
		"requirements/URS-3.md":  "---\nkey: URS-3\n---\n# Nobody tests this yet\n",
		"requirements/URS-4.md":  "---\nkey: URS-4\n---\n# Data files are read as given\n",
	}
	for k, v := range files {
		all[k] = v
	}
	for rel, body := range all {
		if body == "" {
			continue
		}
		p := filepath.Join(src, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return src
}

// The scripts the runs below read; a run is checked against the file of its step.
const (
	lmR     = "print(coef(lm(dist ~ speed, cars)))\n"
	fitR    = "d <- read.csv('data.csv'); print(mean(d$x))\n"
	dataCSV = "x\n1\n2\n"
	// lm's output with one number changed: the tool-wide normaliser's counter-case.
	changedLm = "(Intercept) -17.59 speed 3.93\ntime 0.1\n"
	rngR      = "print(runif(1))\n"
	fencesR   = "writeLines(grep('^time', readLines(commandArgs(TRUE)[1]), invert=TRUE, value=TRUE), commandArgs(TRUE)[2])\n"
)

// referenceRuns measures the three members once each, and the tool-wide normaliser after each.
func referenceRuns(r *runner) ReferenceRuns {
	runs := ReferenceRuns{Registry: r.registry(), Root: r.root(), Pub: r.pub, ByMember: map[string]string{
		"lm":  r.run("Rscript lm.R", map[string]string{"lm.R": lmR}, map[string]string{"ref/lm/lm.out": "(Intercept) -17.58 speed 3.93\ntime 0.1\n"}),
		"fit": r.run("Rscript fit.R", map[string]string{"fit.R": fitR, "data.csv": dataCSV}, map[string]string{"ref/fit/fit.out": "1.5\ntime 0.2\n"}),
		"rng": r.run("Rscript rng.R", map[string]string{"rng.R": rngR}, map[string]string{"ref/rng/rng.out": "0.2875775\ntime 0.3\n"}),
	}}
	for m, out := range map[string][2]string{"lm": {"(Intercept) -17.58 speed 3.93\n", "time 0.1\n"}, "fit": {"1.5\n", "time 0.2\n"}, "rng": {"0.2875775\n", "time 0.3\n"}} {
		runs.ByMember[m+".fences"] = r.run("Rscript fences.R", map[string]string{"fences.R": fencesR, "output": out[0] + out[1]},
			map[string]string{"ref/" + m + "/normalized.out": out[0]})
	}
	runs.ByMember["lm.fences/changed"] = r.run("Rscript fences.R", map[string]string{"fences.R": fencesR, "output": changedLm},
		map[string]string{"ref/changed/normalized.out": "(Intercept) -17.59 speed 3.93\n"})
	return runs
}

func TestBuildTool_BuildsAQualifiableToolPackage(t *testing.T) {
	r := newRunner(t)
	dir := filepath.Join(t.TempDir(), "jam-r")
	p, rev, err := BuildTool(dir, testVersion, toolSrc(t, nil, nil), referenceRuns(r), newKey(t), Options{Clock: fixedClock()})
	if err != nil {
		t.Fatal(err)
	}
	if probs := p.Verify(); len(probs) > 0 {
		t.Fatalf("Verify: %v", probs)
	}
	if probs := rev.ToolProblems(); len(probs) > 0 {
		t.Fatalf("ToolProblems: %v", probs)
	}
	sealed, _, err := p.Sealed()
	if err != nil || sealed.ID != rev.ID {
		t.Fatalf("the built revision must be the sealed one (%v)", err)
	}
	spec, err := rev.Spectrum()
	if err != nil || spec == nil || len(spec.Members) != 2 {
		t.Fatalf("spectrum %+v (%v): want lm and fit, not the counter-case", spec, err)
	}
	ray, _ := rev.Ray()
	if spec.Normalizer != "" {
		t.Errorf("the spectrum names the normalizer %s; it is a step of each member", spec.Normalizer)
	}
	if id, err := spec.ID(); err != nil || !strings.HasPrefix(id, "sha256:") {
		t.Errorf("spectrum id %q (%v)", id, err)
	}
	if imp, err := rev.ImproveDefaults(); err != nil || imp == nil || imp.Instance != "jam-r 4.4" || imp.ToolType != "R" {
		t.Errorf("improve defaults %+v (%v)", imp, err)
	}
	if progs, _ := rev.Programs(); len(progs) != 1 || progs[0] != "Rscript" {
		t.Errorf("programs %v", progs)
	}
	if hid, _ := rev.Hidden(); len(hid) != 1 || hid[0].Target != "/opt/tool/licence.lic" {
		t.Errorf("hidden %v", hid)
	}
	call, err := rev.MemberInvocation("fit")
	if err != nil || strings.Join(call.Argv, " ") != "Rscript fit.R" || call.Inputs["data.csv"] == "" ||
		call.Output != "fit.out" || call.Image != testToolImage {
		t.Errorf("invocation %+v (%v)", call, err)
	}
	recs, err := rev.ReferenceRecords()
	if err != nil || len(recs) != 6 {
		t.Errorf("reference records: %d (%v), want the three runs and the normaliser after each", len(recs), err)
	}
	for _, st := range ray.Steps {
		if st.ID == "fit" && len(st.Verifies) != 2 {
			t.Errorf("fit verifies %v, want two requirement hashes", st.Verifies)
		}
	}
	user := t.TempDir()
	if in, err := p.Install(testVersion, filepath.Join(user, "plankton"), filepath.Join(user, "nekton")); err != nil || in.Claims == 0 {
		t.Fatalf("install %+v (%v)", in, err)
	}
}

// Coverage follows plankton's spectrum check: a fulfilled member passes its requirements, a failed
// one fails them, a counter-case alone is inapplicable, a requirement nobody verifies is untested.
func TestCoverage_FollowsTheSpectrumCheck(t *testing.T) {
	r := newRunner(t)
	runs := referenceRuns(r)
	_, rev, err := BuildTool(filepath.Join(t.TempDir(), "jam-r"), testVersion, toolSrc(t, nil, nil), runs, newKey(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	before, err := rev.Coverage(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range before {
		if c.Outcome != EarlUntested {
			t.Errorf("%s before any check: %s", c.Key, c.Outcome)
		}
	}

	// A candidate environment: lm gives the reference bytes, fit gives other ones.
	cand := newRunner(t)
	reg, err := pregistry.Open(cand.registry())
	if err != nil {
		t.Fatal(err)
	}
	recs, _ := rev.ReferenceRecords()
	for _, env := range recs {
		if _, _, err := reg.Add(env); err != nil {
			t.Fatal(err)
		}
	}
	lm := "(Intercept) -17.58 speed 3.93\n"
	cand.run("Rscript lm.R in candidate", map[string]string{"lm.R": "x"}, map[string]string{"c/lm.out": lm})
	cand.run("Rscript fit.R in candidate", map[string]string{"fit.R": "y"}, map[string]string{"c/fit.out": "1.6\n"})
	reg, _ = pregistry.Open(cand.registry())
	res, err := rev.SpectrumCheck(reg, map[string]string{
		"lm": core.HashBytes([]byte(lm)), "fit": core.HashBytes([]byte("1.6\n"))})
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome() != spectrum.OutcomeFailed {
		t.Fatalf("outcome %s: %+v", res.Outcome(), res.Members)
	}
	cov, err := rev.Coverage(&res)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"URS-1": EarlFailed, "URS-2": EarlInapplicable, "URS-3": EarlUntested, "URS-4": EarlFailed}
	for _, c := range cov {
		if want[c.Key] != c.Outcome {
			t.Errorf("%s: %s, want %s (by %v)", c.Key, c.Outcome, want[c.Key], c.By)
		}
	}
	if len(cov) != 4 {
		t.Errorf("coverage has %d requirements, want 4", len(cov))
	}

	// With lm alone checked, URS-1 cannot be told: fit, which also verifies it, was not checked.
	res, _ = rev.SpectrumCheck(reg, map[string]string{"lm": core.HashBytes([]byte(lm))})
	cov, _ = rev.Coverage(&res)
	for _, c := range cov {
		if c.Key == "URS-1" && c.Outcome != EarlCantTell {
			t.Errorf("URS-1 with fit unchecked: %s", c.Outcome)
		}
	}
}

func TestBuildTool_Refuses(t *testing.T) {
	cases := map[string]struct {
		edit  func(m map[string]any)
		files map[string]string
		runs  func(ReferenceRuns) ReferenceRuns
		want  string
	}{
		"an image not pinned by digest": {edit: func(m map[string]any) { m["image"] = "oci://docker.io/r-base:4.4" }, want: "image"},
		"no programs":                   {edit: func(m map[string]any) { delete(m, "programs") }, want: "programs"},
		"an unknown field":              {edit: func(m map[string]any) { m["imgae"] = "x" }, want: "imgae"},
		"a requirement key nobody has": {edit: func(m map[string]any) {
			m["members"].([]map[string]any)[0]["verifies"] = []string{"URS-9"}
		}, want: "URS-9"},
		"a member without a measured run": {runs: func(r ReferenceRuns) ReferenceRuns {
			delete(r.ByMember, "fit")
			return r
		}, want: "fit"},
		"a run for no member": {runs: func(r ReferenceRuns) ReferenceRuns {
			r.ByMember["ghost"] = r.ByMember["lm"]
			return r
		}, want: "ghost"},
		"a carried licence": {files: map[string]string{"requirements/licence.lic": "SECRET"}, want: "hidden licence"},
		"a normaliser image not pinned": {edit: func(m map[string]any) {
			n := m["normalizer"].(map[string]any)
			n["image"], n["command"] = "oci://docker.io/library/busybox:latest", "sh\n<command-file>"
		}, want: "normalizer image"},
		"a normaliser image without a command": {edit: func(m map[string]any) {
			m["normalizer"].(map[string]any)["image"] = testToolImage
		}, want: "normalizer command"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			runs := referenceRuns(newRunner(t))
			if c.runs != nil {
				runs = c.runs(runs)
			}
			_, _, err := BuildTool(filepath.Join(t.TempDir(), "jam-r"), testVersion, toolSrc(t, c.edit, c.files), runs, newKey(t), Options{})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want an error mentioning %q, got %v", c.want, err)
			}
			if testing.Verbose() {
				t.Log(err)
			}
		})
	}
}

// D2: when the image was built, the package carries the signed build record, and it must name the
// image's digest; a record about another image is refused.
func TestBuildTool_BuildRecordMustNameTheImage(t *testing.T) {
	r := newRunner(t)
	digest := testToolImage[strings.LastIndex(testToolImage, "@")+1:]
	record := func(out string) string {
		spec := foton.Spec{Protocol: &foton.ProtocolSpec{Kind: "script", Descriptor: map[string]any{"cmd": "nix build"}},
			Inputs:  []foton.FileSpec{{Path: "flake.nix", Hash: core.HashBytes([]byte("{ }\n"))}},
			Outputs: []foton.FileSpec{{Path: "image", Hash: out}}}
		env, _, err := foton.SignWith(spec, r.priv)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(env)
		return string(raw)
	}
	build := func(m map[string]any) {
		m["build"] = map[string]any{"flake": "flake.nix", "record": "build/record.json"}
	}
	files := map[string]string{"flake.nix": "{ }\n", "build/record.json": record(digest)}
	_, rev, err := BuildTool(filepath.Join(t.TempDir(), "jam-r"), testVersion, toolSrc(t, build, files), referenceRuns(r), newKey(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if probs := rev.ToolProblems(); len(probs) > 0 {
		t.Fatalf("ToolProblems: %v", probs)
	}
	files["build/record.json"] = record(core.HashBytes([]byte("another image")))
	_, _, err = BuildTool(filepath.Join(t.TempDir(), "jam-r"), testVersion, toolSrc(t, build, files), referenceRuns(r), newKey(t), Options{})
	if err == nil || !strings.Contains(err.Error(), "image digest") {
		t.Fatalf("want a refusal naming the image digest, got %v", err)
	}
}

// <output> in the frame is the member's output (nmfe75 <ctl> <lst>); a normaliser with its own image
// and command runs there, not under the tool's frame.
func TestBuildTool_OutputInTheFrameAndAnOwnNormalizer(t *testing.T) {
	busybox := "oci://docker.io/library/busybox@sha256:" + strings.Repeat("2", 64)
	src := toolSrc(t, func(m map[string]any) {
		m["command"] = "Rscript\n<command-file>\n<output>"
		n := m["normalizer"].(map[string]any)
		n["image"], n["command"] = busybox, "sh\n<command-file>"
	}, nil)
	_, r, err := BuildTool(filepath.Join(t.TempDir(), "jam-r"), testVersion, src, referenceRuns(newRunner(t)), newKey(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	call, err := r.MemberInvocation("lm")
	if err != nil || strings.Join(call.Argv, " ") != "Rscript lm.R lm.out" {
		t.Fatalf("argv: %+v %v", call, err)
	}
	ray, _ := r.Ray()
	st := ray.Step("lm.fences")
	if st == nil || st.Protocol.Image != busybox || st.Protocol.Command.Args != "sh\n<command-file>\noutput\nnormalized.out" {
		t.Fatalf("the normaliser step: %+v", st)
	}
}

func TestBuildTool_NamingRule(t *testing.T) {
	r := newRunner(t)
	runs := referenceRuns(r)
	// a new package under a name from before the rule, a revision label that is no version, no spectrum name
	for name, edit := range map[string]func(map[string]any){
		"no publisher": func(m map[string]any) { m["name"] = "jam-r" },
		"no spectrum":  func(m map[string]any) { delete(m, "spectrum") },
		"bad spectrum": func(m map[string]any) { m["spectrum"] = "jam-r@4.4.1" },
	} {
		if _, _, err := BuildTool(filepath.Join(t.TempDir(), "p"), testVersion, toolSrc(t, edit, nil), runs, newKey(t), Options{}); err == nil || !strings.Contains(err.Error(), "naming:") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, _, err := BuildTool(filepath.Join(t.TempDir(), "p"), "v1", toolSrc(t, nil, nil), runs, newKey(t), Options{}); err == nil || !strings.Contains(err.Error(), "revision label") {
		t.Errorf("label v1: %v", err)
	}
	// a package from before the rule keeps its name, its labels and its spectrum named after it
	dir := filepath.Join(t.TempDir(), "legacy")
	legacy := func(m map[string]any) { m["name"] = "jam-r"; delete(m, "spectrum") }
	if _, err := Create(dir, "jam-r", newKey(t), Options{}); err != nil {
		t.Fatal(err)
	}
	_, rev, err := BuildTool(dir, "v2", toolSrc(t, legacy, nil), runs, newKey(t), Options{})
	if err != nil {
		t.Fatalf("legacy package: %v", err)
	}
	if spec, err := rev.Spectrum(); err != nil || spec.Spectrum != "jam-r" {
		t.Errorf("legacy spectrum %v %v", spec, err)
	}
}
