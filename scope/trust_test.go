package scope

import (
	"crypto/ed25519"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitmick/ktonpkg"
	"kton.dev/plankton/core"
	"kton.dev/plankton/foton"
	pregistry "kton.dev/plankton/registry"
	"kton.dev/plankton/spectrum"
)

// trustFixture is jam-r with its fences normaliser: references by ref, and a candidate registry in
// which cand ran lm (the reference bytes) and fit ("time …" lines around the reference value, equal
// after the normaliser). Applications of the normaliser to fit's reference and candidate outputs are
// signed by appKey.
type trustKeys struct {
	ref, cand, pkg ed25519.PublicKey // the reference runner, the candidate runner, the package signer
	other          ed25519.PublicKey // signs a step that only consumes fit's candidate output
}

func trustFixture(t *testing.T, appKey ed25519.PrivateKey) (*Revision, *pregistry.Registry, map[string]string, trustKeys) {
	t.Helper()
	ref := newRunner(t)
	pkgKey := newKey(t)
	_, rev, err := BuildTool(filepath.Join(t.TempDir(), "jam-r"), testVersion, toolSrc(t, nil, nil), referenceRuns(ref), pkgKey, Options{})
	if err != nil {
		t.Fatal(err)
	}
	cand := newRunner(t)
	reg, err := pregistry.Open(cand.registry())
	if err != nil {
		t.Fatal(err)
	}
	recs, _ := rev.ReferenceRecords()
	for _, env := range recs {
		if _, _, err := reg.Add(env); err != nil {
			t.Fatal(err)
		}
	}
	lm := "(Intercept) -17.58 speed 3.93\n"
	fitRef, fitCand := "1.5\n", "time 0.2s\n1.5\n"
	cand.run("Rscript lm.R in candidate", map[string]string{"lm.R": "x"}, map[string]string{"c/lm.out": lm})
	cand.run("Rscript fit.R in candidate", map[string]string{"fit.R": "y"}, map[string]string{"c/fit.out": fitCand})
	ray, err := rev.Ray()
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{fitRef, fitCand} {
		signApplication(t, cand.registry(), ray, core.HashBytes([]byte(raw)), core.HashBytes([]byte(fitRef)), appKey)
	}
	// A step that reads fit's candidate output and is no application of the normaliser (kton-review T1
	// on #15): its signer must not be reported under applications.
	other := newRunner(t)
	consumer := &runner{t: t, dir: cand.dir, priv: other.priv, pub: other.pub}
	consumer.run("Rscript report.R", map[string]string{"c/fit.out": fitCand}, map[string]string{"c/report.txt": "fit 1.5\n"})
	reg, err = pregistry.OpenUnion(cand.registry(), filepath.Join(rev.P.Dir, PlanktonDir))
	if err != nil {
		t.Fatal(err)
	}
	cands := map[string]string{"lm": core.HashBytes([]byte(lm)), "fit": core.HashBytes([]byte(fitCand))}
	return rev, reg, cands, trustKeys{ref: pub(ref.priv), cand: pub(cand.priv), pkg: pub(pkgKey), other: pub(other.priv)}
}

// The package's own records (its steps' potentials and its ray) are signed by the package key; its
// keys/ are a hint, not trust, so a caller that wants them counted trusts that key too.

// signApplication records one application of the revision's normaliser (step fences, hole output):
// raw normalised to normalized, signed by key.
func signApplication(t *testing.T, regDir string, ray *ktonpkg.Ray, raw, normalized string, key ed25519.PrivateKey) {
	t.Helper()
	f, err := ray.Foton("fences", ktonpkg.Bindings{"output": raw}, nil)
	if err != nil {
		t.Fatal(err)
	}
	spec := foton.Spec{Protocol: &foton.ProtocolSpec{Kind: f.Protocol.Kind, Descriptor: f.Protocol.Descriptor}}
	for _, i := range f.Inputs {
		spec.Inputs = append(spec.Inputs, foton.FileSpec{Path: i.Path, Hash: i.Hash})
	}
	spec.Outputs = []foton.FileSpec{{Path: "normalized.out", Hash: normalized}}
	env, _, err := foton.SignWith(spec, key)
	if err != nil {
		t.Fatal(err)
	}
	reg, err := pregistry.Open(regDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := reg.Add(env); err != nil {
		t.Fatal(err)
	}
}

func pub(k ed25519.PrivateKey) ed25519.PublicKey { return k.Public().(ed25519.PublicKey) }

func statusOf(res spectrum.Result) map[string]spectrum.Status {
	out := map[string]spectrum.Status{}
	for _, m := range res.Members {
		out[m.Name] = m.Status
	}
	return out
}

// With the declared keys trusted, the check is the untrusted one: lm identical, fit via.
func TestSpectrumTrusted_TheDeclaredKeysGiveThePlainResult(t *testing.T) {
	_, apps, _ := ed25519.GenerateKey(nil)
	rev, reg, cands, k := trustFixture(t, apps)
	plain, err := rev.SpectrumCheck(reg, cands)
	if err != nil {
		t.Fatal(err)
	}
	if s := statusOf(plain); s["lm"] != spectrum.Identical || s["fit"] != spectrum.Via {
		t.Fatalf("the fixture is not identical/via without trust: %v", s)
	}
	res, rep, err := rev.SpectrumCheckTrusted(reg, []ed25519.PublicKey{k.ref, k.cand, k.pkg, k.other, pub(apps)}, cands)
	if err != nil {
		t.Fatal(err)
	}
	if s := statusOf(res); s["lm"] != spectrum.Identical || s["fit"] != spectrum.Via || res.Outcome() != plain.Outcome() {
		t.Fatalf("trusted: %v (%s), plain %s", s, res.Outcome(), plain.Outcome())
	}
	if rep.Dropped != 0 || rep.Kept == 0 || len(rep.Keys) != 5 {
		t.Fatalf("report: %+v", rep)
	}
	// Per member, who signed what: lm's reference bytes come from the reference runner and (L0) the
	// candidate runner; fit's reference from the reference runner and the normaliser's applications.
	by := map[string]MemberSigners{}
	for _, m := range rep.Members {
		by[m.Name] = m
	}
	id := core.KeyIDHex
	if lm := by["lm"]; !has(lm.Reference, id(k.ref)) || !has(lm.Reference, id(k.cand)) || !has(lm.Candidate, id(k.cand)) || len(lm.Applications) != 0 {
		t.Fatalf("lm signers: %+v", lm)
	}
	if fit := by["fit"]; !has(fit.Reference, id(k.ref)) || strings.Join(fit.Candidate, ",") != id(k.cand) || strings.Join(fit.Applications, ",") != id(pub(apps)) ||
		has(fit.Applications, id(k.other)) {
		t.Fatalf("fit signers: %+v", fit)
	}
}

// qm-oversight N1's negative control: the applications are signed by a key nobody declared. Without
// trust fit is via; trusting the declared keys only, nothing normalises fit's output and it fails.
func TestSpectrumTrusted_AnUndeclaredApplicationDoesNotMakeVia(t *testing.T) {
	_, stranger, _ := ed25519.GenerateKey(nil)
	rev, reg, cands, k := trustFixture(t, stranger)
	plain, _ := rev.SpectrumCheck(reg, cands)
	if statusOf(plain)["fit"] != spectrum.Via {
		t.Fatalf("without trust, any application counts: %v", statusOf(plain))
	}
	res, rep, err := rev.SpectrumCheckTrusted(reg, []ed25519.PublicKey{k.ref, k.cand, k.pkg, k.other}, cands)
	if err != nil {
		t.Fatal(err)
	}
	if s := statusOf(res); s["fit"] == spectrum.Via || s["lm"] != spectrum.Identical || res.Outcome() == spectrum.OutcomeFulfilled {
		t.Fatalf("an undeclared application made fit %s (%s)", s["fit"], res.Outcome())
	}
	if rep.Dropped != 2 {
		t.Fatalf("the two undeclared applications are not left out: %+v", rep)
	}
}

// A candidate run no trusted key signed is not recorded.
func TestSpectrumTrusted_AnUntrustedCandidateIsNotRecorded(t *testing.T) {
	_, apps, _ := ed25519.GenerateKey(nil)
	rev, reg, cands, k := trustFixture(t, apps)
	res, _, err := rev.SpectrumCheckTrusted(reg, []ed25519.PublicKey{k.ref, k.pkg, pub(apps)}, cands)
	if err != nil {
		t.Fatal(err)
	}
	if s := statusOf(res); s["fit"] != spectrum.CandidateNotRecorded {
		t.Fatalf("fit by an untrusted runner: %v", s["fit"])
	}
}

// References no trusted key signed are not recorded either. lm stays identical: its reference bytes
// are also the output of the trusted candidate's run, and a reference is an output hash (SPEC §10).
// The applications stay untrusted here: fences leaves "1.5\n" as it is, so a trusted application of
// fit's reference would itself produce the reference bytes.
func TestSpectrumTrusted_UntrustedReferencesAreNotRecorded(t *testing.T) {
	_, apps, _ := ed25519.GenerateKey(nil)
	rev, reg, cands, k := trustFixture(t, apps)
	res, _, err := rev.SpectrumCheckTrusted(reg, []ed25519.PublicKey{k.cand, k.pkg}, cands)
	if err != nil {
		t.Fatal(err)
	}
	if s := statusOf(res); s["fit"] != spectrum.ReferenceNotRecorded || s["lm"] != spectrum.Identical {
		t.Fatalf("with the reference runner untrusted: %v", s)
	}
}

// A record co-signed by a trusted and an untrusted key keeps only the trusted signature.
func TestTrustedRegistry_KeepsOnlyTrustedSignatures(t *testing.T) {
	_, a, _ := ed25519.GenerateKey(nil)
	_, b, _ := ed25519.GenerateKey(nil)
	spec := foton.Spec{Protocol: &foton.ProtocolSpec{Kind: "script", Descriptor: map[string]any{"cmd": "x"}},
		Outputs: []foton.FileSpec{{Path: "o", Hash: core.HashBytes([]byte("o"))}}}
	ea, _, err := foton.SignWith(spec, a)
	if err != nil {
		t.Fatal(err)
	}
	eb, _, err := foton.SignWith(spec, b)
	if err != nil {
		t.Fatal(err)
	}
	both := ea
	both.Signatures = append(append(ea.Signatures[:0:0], ea.Signatures...), eb.Signatures...)
	src, err := pregistry.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	id, _, err := src.Add(both)
	if err != nil {
		t.Fatal(err)
	}
	out, rep, err := TrustedRegistry(src, []ed25519.PublicKey{pub(a)}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	env, ok := out.Envelope(id)
	if !ok || len(env.Signatures) != 1 || env.Signatures[0].KeyID != core.KeyIDHex(pub(a)) || rep.Kept != 1 {
		t.Fatalf("kept %+v (%v), report %+v", env.Signatures, ok, rep)
	}
	if _, _, err := TrustedRegistry(src, nil, t.TempDir()); err == nil {
		t.Fatal("a trusted check without keys was not refused")
	}
}
