package ext_test

import (
	"testing"

	"github.com/gitmick/ktonpkg/spectra/nonmem/ext"
)

// The tool package's normaliser (tool.json: steps/normalize/normalize-ext.sh in busybox, "sh
// <command-file>", hole in, output normalized) is the potential ext.Ref names; the applications that
// apply --ext signs carry it.
func TestRefIsThePackagesNormalizer(t *testing.T) {
	r, err := ext.Ref()
	if err != nil {
		t.Fatal(err)
	}
	t.Log(r)
	if a, err := ext.Application("sha256:"+zero, "sha256:"+zero); err != nil || a.Protocol.Ref != r {
		t.Fatalf("an application's protocol is %v, the normaliser %s (%v)", a, r, err)
	}
}

const zero = "0000000000000000000000000000000000000000000000000000000000000000"
