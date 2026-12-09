package scope

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"kton.dev/plankton/core"
)

// The verified chain of a scope, cached by content (MH 03.12.2026, kton-coordination dd015938).
//
// Every read of a revision (Claims, Seals, named, ...) used to open the whole nekton store, parse every
// envelope and verify every signature of the scope again: on r-recommended@4.5.1 (26,760 records) one
// revision's Claims took ~4 s, the package's Seals ~3 s, and kton-cockpit pays that per claim it says.
//
// Verified content stays verified. Everything a scope's chain is made of is in that scope's own
// subnekton file (nekton registry.ScopeHeads: the seed, every claim naming the scope, their prevs; no
// other file adds to or takes from it), and so is every twin of its claims (the same payload under
// another signature, which can change who verifies a claim without moving the head). The verified
// chain is therefore cached under
//
//	(scope, sha256 of the scope's file, fingerprint of the package's public keys)
//
// Any line added to the scope, twins included, changes the file; a changed keys/ changes the
// fingerprint; either is a miss, never a stale hit (kton-review F1 on #13: head and length were not
// enough). Only a scope that is one chain (one head, nothing unresolved or unreadable) is cached; a
// fork or a damaged file is read whole, as before.
//
// A hit is checked for its key and its links (from the scope to the recorded head). Its contents
// (Subject, Object, Signer) are taken as written: the cache is the process's own state.
// KTONPKG_CHAIN_CACHE=off reads and verifies everything again.
//
// Two layers: in the process (many reads in one call) and a file per key under the user cache dir (each
// say is its own process). KTONPKG_CHAIN_CACHE names another directory, or "off" for none. A cache that
// cannot be read or written is no cache: the chain is read from the store.

// 2: Signer is the smallest package keyid any line of the claim verifies under (F2); key by file.
// 3: ClaimInfo carries When; an entry written before has none.
const chainCacheVersion = 3

var chainMemo sync.Map // key -> []ClaimInfo

// chainCacheHits counts chains served from either cache layer (for the tests).
var chainCacheHits atomic.Int64

func chainCacheDir() string {
	switch v := os.Getenv("KTONPKG_CHAIN_CACHE"); v {
	case "off":
		return ""
	case "":
		d, err := os.UserCacheDir()
		if err != nil {
			return ""
		}
		return filepath.Join(d, "ktonpkg", "chains")
	default:
		return v
	}
}

// keysPrint is the fingerprint of a key set: sha256 over the sorted hex keys.
func keysPrint(keys []ed25519.PublicKey) string {
	hs := make([]string, len(keys))
	for i, k := range keys {
		hs[i] = hex.EncodeToString(k)
	}
	sort.Strings(hs)
	sum := sha256.Sum256([]byte(strings.Join(hs, "\n")))
	return hex.EncodeToString(sum[:])
}

type chainKey struct {
	Scope, File, Keys string
}

func (k chainKey) name() string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("ktonpkg-chain/%d\n%s\n%s\n%s", chainCacheVersion, k.Scope, k.File, k.Keys)))
	return hex.EncodeToString(sum[:])
}

type cachedChain struct {
	Version int
	chainKey
	Head   string
	Claims []ClaimInfo
}

// fits says whether cs is a chain from scope to head, each claim's prev the claim before it.
func fits(scope, head string, cs []ClaimInfo) bool {
	if len(cs) == 0 || cs[len(cs)-1].ID != head {
		return false
	}
	prev := scope
	for _, c := range cs {
		if c.Prev != prev {
			return false
		}
		prev = c.ID
	}
	return true
}

// scopeFileDigest is the sha256 of the scope's subnekton file in the store at nektonDir. The path is
// nekton's (registry.subnektonPath: objects/scope/<hex>.nekton.jsonl); TestChainCache_TheScopeFileIsNektons
// fails if nekton moves it. No file, or a scope that is not a content hash: no digest, no cache.
func scopeFileDigest(nektonDir, scope string) (string, bool) {
	norm, ok := core.NormalizeContentHash(scope)
	if !ok {
		return "", false
	}
	b, err := os.ReadFile(filepath.Join(nektonDir, "objects", "scope", strings.TrimPrefix(norm, "sha256:")+".nekton.jsonl"))
	if err != nil {
		return "", false
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), true
}

func loadChain(k chainKey) ([]ClaimInfo, bool) {
	if v, ok := chainMemo.Load(k.name()); ok {
		return append([]ClaimInfo(nil), v.(cachedChain).Claims...), true
	}
	dir := chainCacheDir()
	if dir == "" {
		return nil, false
	}
	b, err := os.ReadFile(filepath.Join(dir, k.name()+".json"))
	if err != nil {
		return nil, false
	}
	var c cachedChain
	if json.Unmarshal(b, &c) != nil || c.Version != chainCacheVersion || c.chainKey != k || !fits(k.Scope, c.Head, c.Claims) {
		return nil, false
	}
	chainMemo.Store(k.name(), c)
	return append([]ClaimInfo(nil), c.Claims...), true
}

func storeChain(k chainKey, head string, cs []ClaimInfo) {
	if !fits(k.Scope, head, cs) {
		return
	}
	c := cachedChain{Version: chainCacheVersion, chainKey: k, Head: head, Claims: append([]ClaimInfo(nil), cs...)}
	chainMemo.Store(k.name(), c)
	dir := chainCacheDir()
	if dir == "" || os.MkdirAll(dir, 0o700) != nil {
		return
	}
	b, err := json.Marshal(c)
	if err != nil {
		return
	}
	f, err := os.CreateTemp(dir, ".chain-*")
	if err != nil {
		return
	}
	_, werr := f.Write(b)
	cerr := f.Close()
	if werr != nil || cerr != nil || os.Rename(f.Name(), filepath.Join(dir, k.name()+".json")) != nil {
		os.Remove(f.Name())
	}
}
