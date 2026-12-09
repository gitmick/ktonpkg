package ktonpkg

import (
	"encoding/json"
	"path"
	"strings"
	"testing"

	"kton.dev/plankton/core"
)

const testImage = "oci://docker.io/pandoc/core@sha256:" + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// renderBundle is one step that renders a source with a template; proto is its protocol.
func renderBundle(t *testing.T, proto Protocol, outputs []string) *Bundle {
	t.Helper()
	b := New(t.TempDir(), KindRay, "render")
	sh, _ := b.AddFile("steps/render/render.sh", []byte("pandoc source.md -o document.$1\n"))
	if _, err := b.AddFile("testdaten/source.md", []byte("# Title\n")); err != nil {
		t.Fatal(err)
	}
	b.Ray.Steps = []Step{{ID: "render", Protocol: proto, Params: map[string]string{"format": "docx"},
		Inputs: []Input{
			{Slot: "render.sh", Path: "steps/render/render.sh", Hash: sh, Variable: "command-file"},
			{Slot: "source.md", From: "hole:source"},
		}, Outputs: outputs}}
	b.Ray.Holes = []Hole{{Name: "source", Step: "render", Slot: "source.md", Type: HoleFile, Required: true,
		Default: "testdaten/source.md"}}
	return b
}

// A step that says what it writes needs no reference run to be planned.
func TestPlan_UsesTheStepsOwnOutputs(t *testing.T) {
	b := renderBundle(t, Protocol{Command: &Command{Args: "<command-file>\n<format>"}}, []string{"document.docx"})
	pl, err := b.Plan("work", nil, PlanOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got := pl.Steps[0].Outputs; len(got) != 1 || got[0] != path.Join("work", "render", "document.docx") {
		t.Fatalf("outputs %v", got)
	}
}

// With protocol.image the step names where it runs; the command line stays as written (no line is
// taken away, no Rscript is put in front), and the image is in the plan for the executor to honour.
func TestPlan_ImageIsCarriedAndTheCommandKeptAsWritten(t *testing.T) {
	b := renderBundle(t, Protocol{Image: testImage, Command: &Command{Args: "sh\n<command-file>\n<format>"}},
		[]string{"document.docx"})
	pl, err := b.Plan("work", nil, PlanOptions{})
	if err != nil {
		t.Fatal(err)
	}
	s := pl.Steps[0]
	if s.Image != testImage {
		t.Errorf("image %q", s.Image)
	}
	if want := "cd work/render && sh render.sh docx"; s.Cmd != want {
		t.Errorf("cmd %q, want %q", s.Cmd, want)
	}
}

// The old form keeps working: an image as the first args line (improve) still becomes the plan's
// image, and the command its Rscript line, as before.
func TestPlan_TheImproveArgsLineStillWorks(t *testing.T) {
	line := "docker.io/r/base@sha256:" + strings.Repeat("1", 64)
	b := renderBundle(t, Protocol{Command: &Command{Args: line + "\n<command-file>"}}, []string{"document.docx"})
	pl, err := b.Plan("work", nil, PlanOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if s := pl.Steps[0]; s.Image != line || s.Cmd != "cd work/render && Rscript render.sh" {
		t.Fatalf("image %q, cmd %q", s.Image, s.Cmd)
	}
}

func TestPlan_RefusesAnImageNotPinnedByDigest(t *testing.T) {
	b := renderBundle(t, Protocol{Image: "oci://pandoc/core:latest", Command: &Command{Args: "<command-file>"}},
		[]string{"document.docx"})
	if _, err := b.Plan("work", nil, PlanOptions{}); err == nil || !strings.Contains(err.Error(), "@sha256:") {
		t.Fatalf("want a refusal naming @sha256:, got %v", err)
	}
}

// The image is part of the computation: the same step in another image is another potential. A step
// without the field keeps the identity it had before the field existed.
func TestIdentity_TheImageIsPartOfTheStep(t *testing.T) {
	cmd := &Command{Args: "<command-file>"}
	without := renderBundle(t, Protocol{Command: cmd}, nil)
	with := renderBundle(t, Protocol{Image: testImage, Command: cmd}, nil)
	other := renderBundle(t, Protocol{Image: strings.Replace(testImage, "0123", "4567", 1), Command: cmd}, nil)
	a, _ := without.Ray.FotonID("render", nil, nil)
	b, _ := with.Ray.FotonID("render", nil, nil)
	c, _ := other.Ray.FotonID("render", nil, nil)
	if a == b || b == c {
		t.Fatalf("ids must differ by image: %s %s %s", a, b, c)
	}
	f, err := without.Ray.Foton("render", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, has := f.Protocol.Descriptor["image"]; has {
		t.Fatal("a step without an image must not get an image key (old ids would change)")
	}
}

// An optional hole with no default and no binding is open: nothing to stage from, not the package.
func TestPlan_AnOpenHoleHasAnEmptyFrom(t *testing.T) {
	b := renderBundle(t, Protocol{Command: &Command{Args: "<command-file>\n<format>"}}, []string{"document.docx"})
	s := b.Ray.Step("render")
	s.Inputs = append(s.Inputs, Input{Slot: "resources/", From: "hole:resources"})
	b.Ray.Holes = append(b.Ray.Holes, Hole{Name: "resources", Step: "render", Slot: "resources/", Type: HoleDir})
	pl, err := b.Plan("work", nil, PlanOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range pl.Steps[0].Stage {
		if strings.HasPrefix(st.To, path.Join("work", "render", "resources")) && st.From != "" {
			t.Fatalf("an open hole must have an empty From, got %q", st.From)
		}
	}
}

// Declared conditions change the record, not the computation: the step's potential and the ray's id
// stay what they were without them (qualification, kton-cockpit #321).
func TestIdentity_ConditionsAreNotPartOfTheStep(t *testing.T) {
	cmd := &Command{Args: "<command-file>"}
	without := renderBundle(t, Protocol{Image: testImage, Command: cmd}, nil)
	with := renderBundle(t, Protocol{Image: testImage, Command: cmd}, nil)
	with.Ray.Steps[0].Conditions = []core.Condition{{Kind: "host", Ref: "vm-1/abc"}, {Kind: "session", Ref: "qt-e2e-1"}}
	a, _ := without.Ray.FotonID("render", nil, nil)
	b, _ := with.Ray.FotonID("render", nil, nil)
	ra, _ := without.Ray.ID()
	rb, _ := with.Ray.ID()
	if a != b || ra != rb {
		t.Fatalf("conditions moved the identity: step %s/%s, ray %s/%s", a, b, ra, rb)
	}
	if p := with.Verify(); len(p) > 0 {
		t.Fatalf("well-formed conditions refused: %v", p)
	}
}

func TestStep_ConditionProblems(t *testing.T) {
	type C = core.Condition
	for _, c := range []struct {
		conds []C
		want  string
	}{
		{[]C{{Kind: "host"}}, ""},
		{[]C{{Kind: "host", Ref: "vm-1/abc"}, {Kind: "session", Ref: "qt-e2e-1"}, {Kind: "host", Ref: "vm-2"}}, ""},
		{[]C{{Ref: "vm-1"}}, "has no kind"},
		{[]C{{Kind: " host"}}, "blanks around"},
		{[]C{{Kind: "host", Ref: "x "}}, "blanks around"},
		{[]C{{Kind: "host", Ref: "x"}, {Kind: "host", Ref: "x"}}, "comes twice"},
	} {
		got := strings.Join(Step{ID: "s", Conditions: c.conds}.ConditionProblems(), "; ")
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%+v: got %q, want %q", c.conds, got, c.want)
		}
	}
}

// The JSON shape is the kernel's and the cockpit's: a list of {kind, ref?}; anything else in a
// condition is refused by a strict decode, as scope verticle decodes ray.json.
func TestStep_ConditionsJSON(t *testing.T) {
	dec := func(s string) (Step, error) {
		var st Step
		d := json.NewDecoder(strings.NewReader(s))
		d.DisallowUnknownFields()
		return st, d.Decode(&st)
	}
	st, err := dec(`{"id":"run-members","protocol":{},"inputs":[],"conditions":[{"kind":"host","ref":"uuid/sha"},{"kind":"session","ref":"qt-e2e-1"}]}`)
	if err != nil || len(st.Conditions) != 2 || st.Conditions[0] != (core.Condition{Kind: "host", Ref: "uuid/sha"}) {
		t.Fatalf("decode: %+v %v", st.Conditions, err)
	}
	if _, err := dec(`{"id":"s","protocol":{},"inputs":[],"conditions":[{"kind":"host","value":"x"}]}`); err == nil {
		t.Fatal("a condition with an unknown field was decoded")
	}
	if _, err := dec(`{"id":"s","protocol":{},"inputs":[],"conditions":["host=x"]}`); err == nil {
		t.Fatal("a condition as a string was decoded")
	}
}
