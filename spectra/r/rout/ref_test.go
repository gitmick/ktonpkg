package rout_test

import (
	"testing"

	"github.com/gitmick/ktonpkg/spectra/r/rout"
)

// Every application carries the normaliser's potential (rout.Ref), which is what the r@4.5.1 tool
// packages declare as their spectrum's normalizer.
func TestApplicationsCarryTheRef(t *testing.T) {
	r, err := rout.Ref()
	if err != nil {
		t.Fatal(err)
	}
	t.Log(r)
	z := "sha256:0000000000000000000000000000000000000000000000000000000000000000"
	if a, err := rout.Application(z, z); err != nil || a.Protocol.Ref != r {
		t.Fatalf("an application's protocol is %v, the normaliser %s (%v)", a, r, err)
	}
}
