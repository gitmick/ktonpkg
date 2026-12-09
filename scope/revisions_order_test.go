package scope

import (
	"path/filepath"
	"testing"
)

// Revisions lists versions under the naming rule in version order, r10 after r2 (kton-review on #9).
func TestRevisions_R10AfterR2(t *testing.T) {
	p, err := Create(filepath.Join(t.TempDir(), "p"), "dev.kton/order", newKey(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range []string{"4.4.1+nix.0123abc.r10", "4.4.1+nix.0123abc.r2"} {
		if _, err := p.NewRevision(l); err != nil {
			t.Fatal(err)
		}
	}
	revs, err := p.Revisions()
	if err != nil || len(revs) != 2 || revs[0].Label != "4.4.1+nix.0123abc.r2" || revs[1].Label != "4.4.1+nix.0123abc.r10" {
		t.Fatalf("want r2, r10: %v %v", revs, err)
	}
}
