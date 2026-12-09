package scope

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	nregistry "kton.dev/nekton/registry"
)

// storeBytes is the nekton store of a package as bytes per file. The .seq file is compared without
// its epoch, which a store draws at random when it is created.
func storeBytes(t *testing.T, pkgDir string) map[string]string {
	t.Helper()
	root := filepath.Join(pkgDir, NektonDir)
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() || strings.HasSuffix(path, ".lock") {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if rel == ".seq" {
			var m map[string]any
			if err := json.Unmarshal(b, &m); err != nil {
				return err
			}
			delete(m, "epoch")
			b, _ = json.Marshal(m)
		}
		out[rel] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// A batched build leaves the same store as one full Open + Add per claim (kton-cockpit/kton-review).
func TestBatch_SameBytesAsOneAddPerClaim(t *testing.T) {
	r := newRunner(t)
	key := newKey(t)
	src := toolSrc(t, nil, nil)
	build := func(one bool) map[string]string {
		oneByOne = one
		defer func() { oneByOne = false }()
		dir := filepath.Join(t.TempDir(), "jam-r")
		if _, _, err := BuildTool(dir, testVersion, src, referenceRuns(r), key, Options{Clock: fixedClock()}); err != nil {
			t.Fatal(err)
		}
		return storeBytes(t, dir)
	}
	old, batched := build(true), build(false)
	if len(old) == 0 || len(old) != len(batched) {
		t.Fatalf("files: %d one by one, %d batched", len(old), len(batched))
	}
	for f, b := range old {
		if batched[f] != b {
			t.Errorf("%s differs between one Add per claim and the batch", f)
		}
	}
}

// Another writer into the same scope during a batch forks the chain; the flush refuses that.
func TestBatch_ASecondWriterIntoTheScopeIsRefused(t *testing.T) {
	_, p, r, key := convert(t)
	p.WithSigner(key, Options{Clock: fixedClock()})
	r.P = p
	other, err := Open(p.Dir)
	if err != nil {
		t.Fatal(err)
	}
	other.WithSigner(key, Options{Clock: func() time.Time { return time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC) }})
	p.beginBatch()
	if _, err := r.Claim(p.ID, Description, map[string]any{"value": "im Batch"}); err != nil {
		t.Fatal(err)
	}
	ro := &Revision{P: other, ID: r.ID, Label: r.Label}
	if _, err := ro.Claim(p.ID, Description, map[string]any{"value": "von außen"}); err != nil {
		t.Fatal(err)
	}
	err = p.endBatch()
	if err == nil || !strings.Contains(err.Error(), "another writer") {
		t.Fatalf("a forked scope was not refused: %v", err)
	}
}

// A batch that died mid-way leaves lines on disk without positions. The next write cannot take the
// cheap path (ErrNeedsFullOpen) and goes through a full Open, which numbers them.
func TestBatch_UnnumberedRecordsGoThroughAFullOpen(t *testing.T) {
	_, p, r, key := convert(t)
	p.WithSigner(key, Options{Clock: fixedClock()})
	r.P = p
	for i := 0; i < 3; i++ {
		if _, err := r.Claim(p.ID, Description, map[string]any{"value": fmt.Sprint("vorher ", i)}); err != nil {
			t.Fatal(err)
		}
	}
	// What a batch that wrote its lines and died before writing the positions leaves behind.
	if err := os.Remove(filepath.Join(p.Dir, NektonDir, ".seq")); err != nil {
		t.Fatal(err)
	}
	before := fullOpenFallbacks
	id, err := r.Claim(p.ID, Description, map[string]any{"value": "danach"})
	if err != nil {
		t.Fatalf("a write after unnumbered records: %v", err)
	}
	reg, err := nregistry.Open(filepath.Join(p.Dir, NektonDir))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, rec := range reg.Records(0) {
		if rec.ClaimID == id {
			found = true
		}
	}
	if !found {
		t.Fatal("the claim written through the fallback is not in the store")
	}
	if fullOpenFallbacks != before+1 {
		t.Fatalf("the write did not go through the full Open (%d fallbacks)", fullOpenFallbacks-before)
	}
	if probs := p.Verify(); len(probs) > 0 {
		t.Fatalf("Verify: %v", probs)
	}
}

// BenchmarkClaims_OneScope writes n claims into one revision scope in one batch, past one 2 s chunk.
// go test ./scope -run '^$' -bench Claims -benchtime 1x
func BenchmarkClaims_OneScope(b *testing.B) {
	type c struct {
		n   int
		one bool
	}
	for _, cs := range []c{{1000, false}, {5000, false}, {20000, false}, {1000, true}} {
		n := cs.n
		name := fmt.Sprint("batch-", n)
		if cs.one {
			name = fmt.Sprint("one-by-one-", n) // the path before batching, for comparison
		}
		b.Run(name, func(b *testing.B) {
			oneByOne = cs.one
			defer func() { oneByOne = false }()
			for i := 0; i < b.N; i++ {
				dir := filepath.Join(b.TempDir(), "pkg")
				key := newKey(b)
				p, err := Create(dir, "bench", key, Options{Clock: fixedClock()})
				if err != nil {
					b.Fatal(err)
				}
				r, err := p.NewRevision("v1")
				if err != nil {
					b.Fatal(err)
				}
				start := time.Now()
				p.beginBatch()
				for k := 0; k < n; k++ {
					if _, err := r.Claim(p.ID, Description, map[string]any{"value": fmt.Sprint("claim ", k)}); err != nil {
						b.Fatal(err)
					}
				}
				if err := p.endBatch(); err != nil {
					b.Fatal(err)
				}
				b.ReportMetric(float64(time.Since(start).Microseconds())/float64(n), "µs/claim")
				head, err := p.head(r.ID)
				if err != nil || head == "" {
					b.Fatalf("head %q (%v)", head, err)
				}
			}
		})
	}
}
