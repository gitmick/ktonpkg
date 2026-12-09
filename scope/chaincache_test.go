package scope

import (
	"crypto/ed25519"
	"encoding/base64"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	nregistry "kton.dev/nekton/registry"
	"kton.dev/plankton/core"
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

// A cached chain whose links are broken does not fit.
func TestChainCache_FitsChecksTheLinks(t *testing.T) {
	cs := []ClaimInfo{{ID: "a", Prev: "s"}, {ID: "b", Prev: "a"}}
	if !fits("s", "b", cs) {
		t.Fatal("a linked chain does not fit")
	}
	if fits("s", "a", cs) {
		t.Fatal("a chain fits another head")
	}
	cs[1].Prev = "x"
	if fits("s", "b", cs) {
		t.Fatal("a broken link fits")
	}
}

// The file the key is taken from is the one nekton writes the scope's claims into.
func TestChainCache_TheScopeFileIsNektons(t *testing.T) {
	_, p, r, _ := convert(t)
	cs, err := r.Claims()
	if err != nil || len(cs) == 0 {
		t.Fatalf("no claims: %v", err)
	}
	norm, _ := core.NormalizeContentHash(r.ID)
	b, err := os.ReadFile(filepath.Join(p.Dir, NektonDir, "objects", "scope", strings.TrimPrefix(norm, "sha256:")+".nekton.jsonl"))
	if err != nil {
		t.Fatalf("nekton's scope file moved: %v", err)
	}
	for _, c := range cs {
		if !strings.Contains(string(b), c.ID) {
			t.Fatalf("claim %s is not in the scope file", c.ID)
		}
	}
}

// sealedWithTwin seals r's head, reads the seals once (filling the cache) and adds a twin of the seal
// signed by twinKey: the same payload, another signature, appended as its own line.
func sealedWithTwin(t *testing.T, twinKey ed25519.PrivateKey) (*Package, func() []ClaimInfo) {
	t.Helper()
	_, p, r, key := convert(t)
	p.WithSigner(key, Options{Clock: fixedClock()})
	r.P = p
	seal, err := r.Seal()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Seals(); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(p.Dir, NektonDir)
	reg, err := nregistry.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	var env core.Envelope
	for _, rec := range reg.Records(0) {
		if rec.ClaimID == seal {
			env = rec.Envelope
		}
	}
	payload, err := env.PayloadBytes()
	if err != nil {
		t.Fatal(err)
	}
	twin := core.Envelope{PayloadType: env.PayloadType, Payload: env.Payload}
	twin.Signatures = append(twin.Signatures, struct {
		KeyID string `json:"keyid"`
		Sig   string `json:"sig"`
	}{core.KeyIDHex(twinKey.Public().(ed25519.PublicKey)), base64.StdEncoding.EncodeToString(ed25519.Sign(twinKey, core.PAE(env.PayloadType, payload)))})
	if _, _, err := reg.Add(twin); err != nil {
		t.Fatal(err)
	}
	fresh := func() []ClaimInfo {
		t.Helper()
		t.Setenv("KTONPKG_CHAIN_CACHE", "off")
		forget()
		defer forget()
		s, err := p.Seals()
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	return p, fresh
}

// kton-review F1/F2 (a): a twin of a package seal signed by a foreign key. The seal stays (any line of
// the claim verifying under a package key counts), and the cache agrees with a fresh read.
func TestChainCache_AForeignTwinKeepsTheSeal(t *testing.T) {
	p, fresh := sealedWithTwin(t, newKey(t))
	forget()
	cached, err := p.Seals()
	if err != nil {
		t.Fatal(err)
	}
	f := fresh()
	if len(f) != 1 || !reflect.DeepEqual(cached, f) {
		t.Fatalf("seals: cache %d, fresh %d (want 1 and equal)", len(cached), len(f))
	}
}

// kton-review F1 (b): a seal cached as foreign (no package key verifies it), then a package key
// co-signs it as a twin. The head and length stay; the cache must still see the new signer.
func TestChainCache_ACoSigningTwinIsSeen(t *testing.T) {
	_, p, r, key := convert(t)
	foreign := newKey(t)
	p.WithSigner(foreign, Options{Clock: fixedClock()}) // writes foreign's .pub into keys/
	r.P = p
	seal, err := r.Seal()
	if err != nil {
		t.Fatal(err)
	}
	pub := foreign.Public().(ed25519.PublicKey)
	if err := os.Remove(filepath.Join(p.Dir, KeyDir, core.KeyIDHex(pub)+".pub")); err != nil {
		t.Fatal(err)
	}
	if s, err := p.Seals(); err != nil || len(s) != 0 {
		t.Fatalf("a seal under a key not in keys/ counts: %d %v", len(s), err)
	}
	reg, err := nregistry.Open(filepath.Join(p.Dir, NektonDir))
	if err != nil {
		t.Fatal(err)
	}
	var env core.Envelope
	for _, rec := range reg.Records(0) {
		if rec.ClaimID == seal {
			env = rec.Envelope
		}
	}
	payload, _ := env.PayloadBytes()
	twin := core.Envelope{PayloadType: env.PayloadType, Payload: env.Payload}
	twin.Signatures = append(twin.Signatures, struct {
		KeyID string `json:"keyid"`
		Sig   string `json:"sig"`
	}{core.KeyIDHex(key.Public().(ed25519.PublicKey)), base64.StdEncoding.EncodeToString(ed25519.Sign(key, core.PAE(env.PayloadType, payload)))})
	if _, _, err := reg.Add(twin); err != nil {
		t.Fatal(err)
	}
	forget()
	s, err := p.Seals()
	if err != nil || len(s) != 1 || s[0].ID != seal {
		t.Fatalf("the co-signed seal is not seen: %d %v", len(s), err)
	}
}

// A claim's when comes back as signed, from the store and from the cache alike; an entry of an older
// cache version (without When) is not read.
func TestChainCache_WhenIsTheSignedTime(t *testing.T) {
	_, p, r, key := convert(t)
	p.WithSigner(key, Options{Clock: func() time.Time { return time.Date(2026, 12, 9, 3, 0, 0, 0, time.UTC) }})
	r.P = p
	id, err := r.Claim(p.ID, Description, map[string]any{"value": "sealed later"})
	if err != nil {
		t.Fatal(err)
	}
	for _, layer := range []string{"store", "memory", "file"} {
		if layer == "file" {
			forget()
		}
		cs, err := r.Claims()
		if err != nil {
			t.Fatal(err)
		}
		last := cs[len(cs)-1]
		if last.ID != id || last.When != "2026-12-09T03:00:00Z" {
			t.Fatalf("%s: when %q of %s, want 2026-12-09T03:00:00Z", layer, last.When, last.ID)
		}
		for _, c := range cs {
			if c.When == "" {
				t.Fatalf("%s: claim %s has no when", layer, c.ID)
			}
		}
	}
}
