package scope

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// The tests never write into the user's cache dir.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "ktonpkg-chains-")
	if err != nil {
		panic(err)
	}
	os.Setenv("KTONPKG_CHAIN_CACHE", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// forget drops the in-process layer, as a new process starts without it.
func forget() {
	chainMemo.Range(func(k, _ any) bool { chainMemo.Delete(k); return true })
}

func readWhole(t *testing.T, p *Package, scope string) []ClaimInfo {
	t.Helper()
	keys, _ := p.keys()
	cs, err := p.readChain(scope, keys)
	if err != nil {
		t.Fatal(err)
	}
	return cs
}

// A cached chain is the chain read from the whole store, from memory and from the file alike.
func TestChainCache_AHitIsTheChainReadWhole(t *testing.T) {
	_, p, r, _ := convert(t)
	want := readWhole(t, p, r.ID)
	for _, layer := range []string{"store", "memory", "file"} {
		if layer == "file" {
			forget()
		}
		before := chainCacheHits.Load()
		got, err := r.Claims()
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: the chain differs from the one read whole", layer)
		}
		if hit := chainCacheHits.Load() > before; hit != (layer != "store") {
			t.Fatalf("%s: hit = %v", layer, hit)
		}
	}
}

// A new claim moves the head: the next read misses and sees it.
func TestChainCache_ANewClaimIsSeen(t *testing.T) {
	_, p, r, key := convert(t)
	p.WithSigner(key, Options{Clock: fixedClock()})
	r.P = p
	if _, err := r.Claims(); err != nil {
		t.Fatal(err)
	}
	id, err := r.Claim(p.ID, Description, map[string]any{"value": "neu"})
	if err != nil {
		t.Fatal(err)
	}
	before := chainCacheHits.Load()
	cs, err := r.Claims()
	if err != nil {
		t.Fatal(err)
	}
	if cs[len(cs)-1].ID != id || chainCacheHits.Load() != before {
		t.Fatalf("the new claim is not the head of a fresh read (hits %d)", chainCacheHits.Load()-before)
	}
}

// Another key set is another cache entry: removing the package's keys leaves no verified signer.
func TestChainCache_ChangedKeysAreAMiss(t *testing.T) {
	_, p, r, _ := convert(t)
	cs, err := r.Claims()
	if err != nil || cs[0].Signer == "" {
		t.Fatalf("no verified signer to begin with: %v", err)
	}
	if err := os.RemoveAll(filepath.Join(p.Dir, KeyDir)); err != nil {
		t.Fatal(err)
	}
	cs, err = r.Claims()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cs {
		if c.Signer != "" {
			t.Fatalf("%s keeps the signer %s without keys/", c.ID, c.Signer)
		}
	}
}

// A cache file that does not fit its key (edited, truncated) is not used.
func TestChainCache_ABadFileIsNotUsed(t *testing.T) {
	_, p, r, _ := convert(t)
	want := readWhole(t, p, r.ID)
	if _, err := r.Claims(); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(chainCacheDir(), "*.json"))
	if len(files) == 0 {
		t.Fatal("no cache file written")
	}
	for _, f := range files {
		if err := os.WriteFile(f, []byte(`{"Version":1,"Claims":[]}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	forget()
	before := chainCacheHits.Load()
	got, err := r.Claims()
	if err != nil {
		t.Fatal(err)
	}
	if chainCacheHits.Load() != before || !reflect.DeepEqual(got, want) {
		t.Fatal("a damaged cache file was used")
	}
}

// A cached chain whose links are broken does not fit its key.
func TestChainCache_FitsChecksTheLinks(t *testing.T) {
	cs := []ClaimInfo{{ID: "a", Prev: "s"}, {ID: "b", Prev: "a"}}
	k := chainKey{Scope: "s", Head: "b", Len: 2}
	if !k.fits(cs) {
		t.Fatal("a linked chain does not fit")
	}
	cs[1].Prev = "x"
	if k.fits(cs) {
		t.Fatal("a broken link fits")
	}
}
