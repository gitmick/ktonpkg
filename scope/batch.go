package scope

import (
	"errors"
	"fmt"
	"path/filepath"

	nregistry "kton.dev/nekton/registry"
	"kton.dev/plankton/core"
)

// Writing many claims (a tool package of 146 members writes ~13k into one revision scope).
//
// Each claim used to open the whole nekton store twice: head() to find its prev, addClaim() to add it.
// Every claim re-read the store, so a build was quadratic in its claims (r-recommended@4.5.1 v2:
// ~600 GB read, 23 h CPU). Following kton-cockpit and kton-review (03.12.2026, nekton v0.5.3):
//
//   - outside a batch, a claim's prev comes from registry.ScopeHeads (reads only that scope's file)
//     and the claim goes in through OpenForWrite + AddAll (loads only that scope's file);
//   - inside a batch (the builders), claims are signed in order with each prev taken from the claim
//     signed before it (claim ids are content-derived, so the chain is known before anything is
//     written), and written by one OpenForWrite + AddAll per flush. AddAll holds the write lock per
//     2 s chunk and reads each touched scope file once per chunk: linear in the claims.
//
// A flush happens before every read of the store (head, chain, seeds, Verify), so readers inside a
// batch see what was claimed before them. After a flush each scope written must have exactly one head,
// the last claim written into it: a second writer into the same scope meanwhile would have forked
// the chain, and that is refused rather than left behind. A refused envelope is an error (the first
// one is named). A store with records not yet numbered (a batch that died mid-way) makes the cheap
// path refuse with ErrNeedsFullOpen; the flush then writes through a full Open, as nekton's WriteTo
// does. The bytes on disk are what one Add per claim leaves (AddAll's contract; tested here).

type claimBatch struct {
	envs  []core.Envelope
	ids   []string
	heads map[string]string // scope -> the last claim signed into it in this batch
	dirty map[string]bool   // scopes written by envs not flushed yet, or flushed and not checked
}

// oneByOne is the path before batching (one full Open + Add per claim), for the test that the bytes on
// disk are the same either way. Never set outside tests.
var oneByOne = false

// addOne is the old write path: open the store whole and add one envelope.
func addOne(dir string, env core.Envelope, id string) error {
	reg, err := nregistry.Open(dir)
	if err != nil {
		return err
	}
	if _, _, err := reg.Add(env); err != nil {
		return fmt.Errorf("the nekton registry refused %s: %w", id, err)
	}
	return nil
}

// beginBatch starts collecting claims; endBatch writes what is left and ends it. Nested begins are
// one batch.
func (p *Package) beginBatch() {
	if p.batch == nil && !oneByOne {
		p.batch = &claimBatch{heads: map[string]string{}, dirty: map[string]bool{}}
	}
}

func (p *Package) endBatch() error {
	if p.batch == nil {
		return nil
	}
	err := p.flush()
	p.batch = nil
	return err
}

// flush writes the batch's pending claims and checks the heads of the scopes it wrote.
func (p *Package) flush() error {
	b := p.batch
	if b == nil || len(b.envs) == 0 {
		return nil
	}
	envs, ids := b.envs, b.ids
	b.envs, b.ids = nil, nil
	if err := addAll(filepath.Join(p.Dir, NektonDir), envs, ids); err != nil {
		return err
	}
	for scope := range b.dirty {
		sh, err := nregistry.ScopeHeads(scope, filepath.Join(p.Dir, NektonDir))
		if err != nil {
			return err
		}
		if len(sh.Heads) != 1 || sh.Heads[0] != b.heads[scope] {
			return fmt.Errorf("scope %s has the heads %v after this batch, want only %s: another writer added to it meanwhile",
				short(scope), sh.Heads, short(b.heads[scope]))
		}
		delete(b.dirty, scope)
	}
	return nil
}

// addAll writes envs into the store at dir in order: OpenForWrite + AddAll, or a full Open + AddAll
// when the store needs it. The first refused envelope is the error.
func addAll(dir string, envs []core.Envelope, ids []string) error {
	write := func(open func(string) (*nregistry.Registry, error)) ([]nregistry.AddResult, error) {
		reg, err := open(dir)
		if err != nil {
			return nil, err
		}
		return reg.AddAll(envs)
	}
	res, err := write(nregistry.OpenForWrite)
	if errors.Is(err, nregistry.ErrNeedsFullOpen) || refusedFor(res, nregistry.ErrNeedsFullOpen) {
		// Adding an envelope twice is a no-op, so the ones the cheap path wrote are kept as they are.
		fullOpenFallbacks++
		res, err = write(nregistry.Open)
	}
	if err != nil {
		return fmt.Errorf("the nekton registry: %w", err)
	}
	for i, r := range res {
		if r.Err != nil {
			return fmt.Errorf("the nekton registry refused %s (claim %d of %d): %w", ids[i], i+1, len(envs), r.Err)
		}
	}
	return nil
}

// fullOpenFallbacks counts writes that needed the full Open (for the test).
var fullOpenFallbacks int

func refusedFor(res []nregistry.AddResult, target error) bool {
	for _, r := range res {
		if errors.Is(r.Err, target) {
			return true
		}
	}
	return false
}
