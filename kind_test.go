package ktonpkg

import (
	"strings"
	"testing"
)

// Without a kind a step keeps the id it had before the field existed. The two ids are from main at
// 1a1895a; if they move, every recorded run and every sealed package is cut off from its step.
func TestIdentity_AStepWithoutAKindKeepsItsID(t *testing.T) {
	cmd := &Command{Args: "<command-file>"}
	for _, c := range []struct {
		name  string
		proto Protocol
		want  string
	}{
		{"no image", Protocol{Command: cmd}, "sha256:1a110c7d006b42b92b7acd0527695d0039d53e65af3c813c88d9d96c447d3b5a"},
		{"image", Protocol{Image: testImage, Command: cmd}, "sha256:bda177c874d0fe54a924c9897b3ee17d0f105e8b1ba9d2c0f986360f599f3294"},
	} {
		for _, kind := range []string{"", KindImprove} {
			c.proto.Kind = kind
			f, err := renderBundle(t, c.proto, nil).Ray.Foton("render", nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			if f.Protocol.Kind != "improve.tool" {
				t.Errorf("%s, kind %q: the record says %q", c.name, kind, f.Protocol.Kind)
			}
			if id, _ := f.FotonID(); id != c.want {
				t.Errorf("%s, kind %q: id %s, want %s", c.name, kind, id, c.want)
			}
		}
	}
}

// The kind is part of the identity: of the potential and of the key a run is reused by.
func TestIdentity_TheKindIsPartOfTheStep(t *testing.T) {
	cmd := &Command{Args: "<command-file>\n<format>"}
	def := renderBundle(t, Protocol{Image: testImage, Command: cmd}, nil)
	oci := renderBundle(t, Protocol{Kind: KindOCI, Image: testImage, Command: cmd}, nil)
	f, err := oci.Ray.Foton("render", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if f.Protocol.Kind != "oci.tool" {
		t.Fatalf("the record says %q", f.Protocol.Kind)
	}
	a, _ := def.Ray.FotonID("render", nil, nil)
	b, _ := oci.Ray.FotonID("render", nil, nil)
	if a == b {
		t.Fatal("the same step under another kind has the same id")
	}
	bind := Bindings{"source": "sha256:" + strings.Repeat("1", 64)}
	ka, err := def.Ray.ActionKey("render", bind, nil)
	if err != nil {
		t.Fatal(err)
	}
	kb, err := oci.Ray.ActionKey("render", bind, nil)
	if err != nil {
		t.Fatal(err)
	}
	if ka == kb {
		t.Fatal("the same step under another kind has the same action key")
	}
}

func TestIdentity_KindsThatAreRefused(t *testing.T) {
	cmd := &Command{Args: "<command-file>"}
	for _, c := range []struct {
		name  string
		proto Protocol
		want  string
	}{
		{"unknown", Protocol{Kind: "oci.tools", Image: testImage, Command: cmd}, `"oci.tools" is not one of improve.tool, oci.tool`},
		{"oci without an image", Protocol{Kind: KindOCI, Command: cmd}, "needs an image pinned by digest"},
		{"oci with a cut digest", Protocol{Kind: KindOCI, Image: "oci://pandoc/core@sha256:0123", Command: cmd}, "needs an image pinned by digest"},
		{"oci with a tag", Protocol{Kind: KindOCI, Image: "oci://pandoc/core:3.5", Command: cmd}, "needs an image pinned by digest"},
	} {
		b := renderBundle(t, c.proto, nil)
		if _, err := b.Ray.FotonID("render", nil, nil); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want a refusal with %q, got %v", c.name, c.want, err)
		}
		if _, err := b.Ray.ID(); err == nil {
			t.Errorf("%s: the ray has an id", c.name)
		}
	}
}
