package scope

import (
	"strings"
	"testing"

	"github.com/gitmick/ktonpkg"
)

const kindImage = "oci://docker.io/library/busybox@sha256:" + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func kindRay(protocol string) map[string]string {
	return map[string]string{
		"mcp/render.json": "",
		"steps/render.sh": "cat source.txt > out.txt\n",
		"ray.json": `{"name":"render","steps":[{"id":"render","protocol":` + protocol + `,
			"inputs":[{"slot":"render.sh","path":"steps/render.sh","variable":"command-file"},{"slot":"source.txt","from":"hole:source"}],
			"outputs":["out.txt"]}],"holes":[{"name":"source","step":"render","slot":"source.txt","type":"file","required":true,"default":"steps/render.sh"}]}`,
	}
}

// A step's kind survives the package: it is in the signed record and comes back with the ray, so the
// ray read back has the identity of the one that was built.
func TestRay_TheKindReadsBack(t *testing.T) {
	const rest = `"image":"` + kindImage + `","command":{"args":"sh\n<command-file>"}}`
	ids := map[string]string{}
	for _, c := range []struct{ name, protocol, kind, back string }{
		{"none", `{` + rest, ktonpkg.KindImprove, ""},
		{"the default written out", `{"kind":"improve.tool",` + rest, ktonpkg.KindImprove, ""},
		{"oci", `{"kind":"oci.tool",` + rest, ktonpkg.KindOCI, ktonpkg.KindOCI},
	} {
		r, err := buildUI(t, kindRay(c.protocol))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		ray, err := r.Ray()
		if err != nil {
			t.Fatal(err)
		}
		if got := ray.Step("render").Protocol.Kind; got != c.back {
			t.Errorf("%s: reads back as %q, want %q", c.name, got, c.back)
		}
		f, err := ray.Foton("render", nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if f.Protocol.Kind != c.kind {
			t.Errorf("%s: the record says %q, want %q", c.name, f.Protocol.Kind, c.kind)
		}
		if ps := r.P.Verify(); len(ps) > 0 {
			t.Errorf("%s: %v", c.name, ps)
		}
		if ids[c.name], err = r.RayID(); err != nil {
			t.Fatal(err)
		}
	}
	if ids["none"] != ids["the default written out"] || ids["none"] == ids["oci"] {
		t.Errorf("ray ids: %v", ids)
	}
	_, err := buildUI(t, kindRay(`{"kind":"tool",`+rest))
	if err == nil || !strings.Contains(err.Error(), `protocol.kind "tool" is not one of`) {
		t.Errorf("an unknown kind: %v", err)
	}
}
