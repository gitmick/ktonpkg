package scope

import (
	"crypto/ed25519"
	"fmt"
	"os"
	"sort"

	"kton.dev/plankton/core"
	pregistry "kton.dev/plankton/registry"
	"kton.dev/plankton/spectrum"
)

// A spectrum check under trusted keys (MH 03.12.2026, after the TQs; qm-oversight N1).
//
// plankton's spectrum.Check does not verify signatures (SPEC §8): a reference, a candidate or a
// normaliser application counts because it is in the registry, whoever signed it. A "via" then shows
// only that some record of that output exists, not that the declared producer made it. And an
// application's id does not bind its signer, so an application signed by anyone could stand in for
// the declared one (qualification, tq.tools@1).
//
// SpectrumCheckTrusted checks over a copy of the registry that holds only what a trusted key signed:
// every record whose envelope verifies under one of the keys, with only its verifying signatures (a
// record co-signed by an untrusted key keeps the trusted signature only). A record no trusted key
// signed is left out before anything is indexed, so it cannot occupy an id, produce an output or
// normalise one. The comparison is then plankton's spectrum.Check, unchanged.

// TrustReport says what a trusted check kept: the key ids trusted, the records kept and left out,
// and per member which trusted keys signed what the check used.
//
// The trusted set has no roles: a record signed by the candidates' key could stand in as a reference,
// or the reverse (qualification on #15). Members says, per member, the key ids that signed the
// producers of the reference output, of the candidate output, and the normaliser's applications to
// either, so a reader can hold each to its role.
type TrustReport struct {
	Keys    []string        `json:"keys"`
	Kept    int             `json:"kept"`
	Dropped int             `json:"dropped"`
	Members []MemberSigners `json:"members,omitempty"`
}

// MemberSigners are the trusted key ids behind one member's result.
type MemberSigners struct {
	Name         string   `json:"name"`
	Reference    []string `json:"reference"`              // signers of the producers of the reference output
	Candidate    []string `json:"candidate,omitempty"`    // signers of the producers of the candidate output
	Applications []string `json:"applications,omitempty"` // signers of the normaliser's applications to either
}

// TrustedRegistry adds to a new registry at dir every record of reg that a key in keys signed, each
// with only the signatures that verify under one of them.
func TrustedRegistry(reg *pregistry.Registry, keys []ed25519.PublicKey, dir string) (*pregistry.Registry, TrustReport, error) {
	rep := TrustReport{Keys: keyIDs(keys)}
	if len(keys) == 0 {
		return nil, rep, fmt.Errorf("no trusted keys: a trusted check needs at least one")
	}
	out, err := pregistry.Open(dir)
	if err != nil {
		return nil, rep, err
	}
	for _, rec := range reg.Records(0) {
		env, ok := trustedOnly(rec.Envelope, keys)
		if !ok {
			rep.Dropped++
			continue
		}
		if _, _, err := out.Add(env); err != nil {
			return nil, rep, fmt.Errorf("record %s: %w", short(rec.FotonID), err)
		}
		rep.Kept++
	}
	return out, rep, nil
}

// trustedOnly is env with the signatures that verify under a key in keys; false when none does.
func trustedOnly(env core.Envelope, keys []ed25519.PublicKey) (core.Envelope, bool) {
	kept := env
	kept.Signatures = nil
	for _, s := range env.Signatures {
		one := env
		one.Signatures = append(env.Signatures[:0:0], s)
		for _, ok := range core.VerifiedKeys(one, keys) {
			if ok {
				kept.Signatures = append(kept.Signatures, s)
				break
			}
		}
	}
	return kept, len(kept.Signatures) > 0
}

// keyIDs are the distinct key ids of keys, sorted (a key in the directory twice is one key).
func keyIDs(keys []ed25519.PublicKey) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		if id := core.KeyIDHex(k); !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// SpectrumCheckTrusted is SpectrumCheck over the records of reg that a key in keys signed.
func (r *Revision) SpectrumCheckTrusted(reg *pregistry.Registry, keys []ed25519.PublicKey, candidates map[string]string) (spectrum.Result, TrustReport, error) {
	dir, err := os.MkdirTemp("", "ktonpkg-trusted-")
	if err != nil {
		return spectrum.Result{}, TrustReport{}, err
	}
	defer os.RemoveAll(dir)
	trusted, rep, err := TrustedRegistry(reg, keys, dir)
	if err != nil {
		return spectrum.Result{}, rep, err
	}
	res, err := r.SpectrumCheck(trusted, candidates)
	if err != nil {
		return res, rep, err
	}
	for _, m := range res.Members {
		ms := MemberSigners{Name: m.Name, Reference: signersOf(trusted, trusted.Producer(m.Reference), keys)}
		if m.Candidate != "" {
			ms.Candidate = signersOf(trusted, trusted.Producer(m.Candidate), keys)
		}
		if res.Normalizer != "" {
			var apps []string
			for _, h := range []string{m.Reference, m.Candidate} {
				for _, id := range trusted.Uses(h) {
					if f, ok := trusted.Foton(id); ok {
						if ref, err := f.Protocol.EffectiveRef(); err == nil && ref == res.Normalizer {
							apps = append(apps, id)
						}
					}
				}
			}
			ms.Applications = signersOf(trusted, apps, keys)
		}
		rep.Members = append(rep.Members, ms)
	}
	return res, rep, nil
}

// signersOf are the distinct ids of the keys in keys that signed the records ids, sorted.
func signersOf(reg *pregistry.Registry, ids []string, keys []ed25519.PublicKey) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, id := range ids {
		env, ok := reg.Envelope(id)
		if !ok {
			continue
		}
		for i, ok := range core.VerifiedKeys(env, keys) {
			if k := core.KeyIDHex(keys[i]); ok && !seen[k] {
				seen[k] = true
				out = append(out, k)
			}
		}
	}
	sort.Strings(out)
	return out
}
