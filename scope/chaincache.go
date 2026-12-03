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
)

// The verified chain of a scope, cached by content (MH 03.12.2026, kton-coordination dd015938).
//
// Every read of a revision (Claims, Seals, named, ...) used to open the whole nekton store, parse every
// envelope and verify every signature of the scope again: on r-recommended@4.5.1 (26,760 records) one
// revision's Claims took ~4 s, the package's Seals ~3 s, and kton-cockpit pays that per claim it says.
//
// Verified content stays verified. A claim id is the hash of its signed payload, and every claim names
// its prev, so the head of a scope fixes every claim in the chain, as a git commit fixes its history.
// The verified chain is therefore cached under
//
//	(scope, head claim id, chain length, the package's public keys)
//
// read with registry.ScopeHeads, which reads only that scope's file. A new claim moves the head; a
// changed keys/ changes the key fingerprint; either is a miss, never a stale hit. Only a scope with
// exactly one head and nothing unresolved or unreadable is cached; a fork or a damaged store is read
// whole, as before. A hit is checked before it is used: same scope, head and length, keys, and each
// claim's prev the claim before it, from the scope to the head.
//
// Two layers: in the process (many reads in one call) and a file per key under the user cache dir (each
// say is its own process). KTONPKG_CHAIN_CACHE names another directory, or "off" for none. A cache that
// cannot be read or written is no cache: the chain is read from the store.

const chainCacheVersion = 1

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
	Scope, Head string
	Len         int
	Keys        string
}

func (k chainKey) name() string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("ktonpkg-chain/%d\n%s\n%s\n%d\n%s", chainCacheVersion, k.Scope, k.Head, k.Len, k.Keys)))
	return hex.EncodeToString(sum[:])
}

type cachedChain struct {
	Version int
	chainKey
	Claims []ClaimInfo
}

// fits says whether cs is the chain k names: k.Len claims, linked from the scope to the head.
func (k chainKey) fits(cs []ClaimInfo) bool {
	if len(cs) != k.Len || len(cs) == 0 || cs[len(cs)-1].ID != k.Head {
		return false
	}
	prev := k.Scope
	for _, c := range cs {
		if c.Prev != prev {
			return false
		}
		prev = c.ID
	}
	return true
}

func loadChain(k chainKey) ([]ClaimInfo, bool) {
	if v, ok := chainMemo.Load(k.name()); ok {
		return append([]ClaimInfo(nil), v.([]ClaimInfo)...), true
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
	if json.Unmarshal(b, &c) != nil || c.Version != chainCacheVersion || c.chainKey != k || !k.fits(c.Claims) {
		return nil, false
	}
	chainMemo.Store(k.name(), c.Claims)
	return append([]ClaimInfo(nil), c.Claims...), true
}

func storeChain(k chainKey, cs []ClaimInfo) {
	if !k.fits(cs) {
		return
	}
	chainMemo.Store(k.name(), append([]ClaimInfo(nil), cs...))
	dir := chainCacheDir()
	if dir == "" || os.MkdirAll(dir, 0o700) != nil {
		return
	}
	b, err := json.Marshal(cachedChain{Version: chainCacheVersion, chainKey: k, Claims: cs})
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
