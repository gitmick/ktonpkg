// Package scope ist das Paketformat als nekton-Scope (kton-cockpit ADR-009).
//
// Ein Paket hat kein eigenes Format mehr. Es ist ein Ausschnitt aus einem Register: plankton-Records
// (Potentiale, Läufe), nekton-Claims über sie, und die Bytes dahinter.
//
// The layout since v0.8.0 (kton-cockpit ADR-016) uses a repository's names under .kton/:
//
//	<package>/
//	  nekton/             the package seed, one sub-seed per revision, the chains, the seals
//	  plankton/           potentials and runs
//	  blobs/<hh>/<hex>    the bytes, by content (plankton's blobstore)
//	  keys/<keyid>.pub    the signers' public keys — a hint, not trust
//	  files/<revision>/   a readable view derived from the rest; it decides nothing
//
// A package in the layout before v0.8.0 moves with Migrate (scope migrate); its ids stay the same.
//
// Der Seed des Pakets nennt das Dokument und bleibt über alle Revisionen gleich; seine Id ist die
// Paket-Id. Jede Revision ist ein Sub-Seed mit dem Paket als parent. Alles, was zu einer Revision
// gehört, hängt in ihrer Kette, in Reihenfolge. Ein Siegel trägt den Kopf einer Revision in die
// Kette des Pakets ein; es darf mehrere geben, auch Zwischensiegel.
//
// Der Seed trägt nur den Namen. Alles andere über das Dokument — Art, Zweck, Verantwortliche —
// steht als Claim in seinem Scope und ist damit geordnet, signiert und änderbar, ohne die
// Paket-Id zu berühren.
//
// Ein Paket ist das nekton der Autorin: was sie gebaut, beschrieben, begründet und versiegelt hat.
// Was beim User geschieht — Installation, Verifikation, Qualifizierung (IQ/OQ), eigene Reviews —,
// gehört in das nekton des Users und verweist von dort per Hash auf Paket, Revision und Siegel.
// Deshalb trägt ein Paket keine verifies- oder qualifies-Claims, und Verify verlangt keine: ein
// Paket ist ohne das Urteil eines Users vollständig, und kein User erbt das Urteil eines anderen.
//
// Was eine Folge von Siegeln bedeutet — freigegeben, in Kraft —, entscheidet hier nichts. Das ist
// eine Regel über die Claims, geprüft mit SPARQL (das Profil einer Paketart), nicht eine Eigenschaft
// des Formats. Verify prüft nur Struktur: Unterschriften, Ketten, Hashes, Vollständigkeit.
//
// Seeds, Ketten und Siegel schreibt der Kernel (kton.dev/nekton), Potentiale und Läufe ebenso
// (kton.dev/plankton). Hier wird keine Identität nachgerechnet.
package scope

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	nclaim "kton.dev/nekton/claim"
	nregistry "kton.dev/nekton/registry"
	"kton.dev/plankton/blobstore"
	"kton.dev/plankton/core"
	pregistry "kton.dev/plankton/registry"

	"github.com/gitmick/ktonpkg"
)

// The places in a package. Since v0.8.0 (ADR-016) they are the names a repository uses under
// .kton/, so a package and a repository read alike: plankton/, nekton/, keys/ (public keys only,
// by key id), blobs/ (plankton's blobstore shape, <hh>/<hex>).
const (
	NektonDir   = "nekton"
	PlanktonDir = "plankton"
	BlobDir     = "blobs"
	KeyDir      = "keys"
	FilesDir    = "files"
)

// Das Vokabular. Veröffentlichte Begriffe, wo es sie gibt.
const (
	// SealPredicate ist das Prädikat, mit dem das kton-cockpit Scopes versiegelt (cockpit scope seal).
	SealPredicate = "https://kton.dev/v/sealedAt"
	// PartOf macht einen Record zum Teil der Revision, in deren Kette der Claim steht.
	PartOf = "http://purl.org/dc/terms/isPartOf"
	// Requires ist eine Bedingung an die Umgebung, etwa ein Werkzeug eines Spectrums.
	Requires = "http://purl.org/dc/terms/requires"
	// Description und Rationale sind die Templates describes und rationale des Cockpits.
	Description = "http://purl.org/dc/terms/description"
	Rationale   = "https://w3id.org/ep-plan#hasRationale"
)

// Package ist ein geöffnetes Paket.
type Package struct {
	Dir  string
	ID   string // die Id des Paket-Seeds
	Name string

	key   ed25519.PrivateKey // nur zum Schreiben
	clock func() time.Time
	batch *claimBatch // claims signed and not yet written (batch.go)
}

// Options steuert das Anlegen.
type Options struct {
	// Clock liefert die Zeit, die in Seeds und Claims steht. Ohne Angabe: jetzt. Eine feste Uhr
	// ergibt feste Ids — für Tests und für Pakete, die reproduzierbar entstehen sollen.
	Clock func() time.Time
	// OnlyMeasured lässt beim Überführen die Referenzausgaben und Dokumente des alten Pakets weg,
	// weil sie mit den Läufen nachkommen, die sie erzeugt haben (Revision.AddRun).
	OnlyMeasured bool
	// Source is what BuildVerticle records as the revision's source. Without it, the git state of
	// the source folder (GitSource).
	Source *Source
}

// Create legt ein Paket an: den Seed, der das Dokument nennt.
func Create(dir, name string, key ed25519.PrivateKey, opt Options) (*Package, error) {
	if name == "" {
		return nil, fmt.Errorf("a package needs a name")
	}
	if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 {
		return nil, fmt.Errorf("%s is not empty: a package is created in a new folder", dir)
	}
	p := &Package{Dir: dir, Name: name, key: key, clock: opt.Clock}
	if p.clock == nil {
		p.clock = time.Now
	}
	for _, d := range []string{NektonDir, PlanktonDir, BlobDir, KeyDir} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			return nil, err
		}
	}
	if err := p.writeKey(); err != nil {
		return nil, err
	}
	id, err := p.seed(name, "")
	if err != nil {
		return nil, err
	}
	p.ID = id
	return p, nil
}

// Open öffnet ein Paket. Das Paket ist der eine Seed ohne parent.
func Open(dir string) (*Package, error) {
	seeds, err := readSeeds(dir)
	if err != nil {
		return nil, err
	}
	var roots []seedInfo
	for _, s := range seeds {
		if s.Parent == "" {
			roots = append(roots, s)
		}
	}
	if len(roots) != 1 {
		return nil, fmt.Errorf("%s: expected exactly one seed without a parent, found %d", dir, len(roots))
	}
	return &Package{Dir: dir, ID: roots[0].ID, Name: roots[0].Name, clock: time.Now}, nil
}

// WithSigner gibt das Paket zum Schreiben frei.
func (p *Package) WithSigner(key ed25519.PrivateKey, opt Options) *Package {
	p.key = key
	if opt.Clock != nil {
		p.clock = opt.Clock
	}
	_ = p.writeKey()
	return p
}

// Revision ist eine Revision des Pakets: ein Sub-Seed.
type Revision struct {
	P     *Package
	ID    string
	Label string
}

// NewRevision öffnet eine Revision.
func (p *Package) NewRevision(label string) (*Revision, error) {
	if label == "" {
		return nil, fmt.Errorf("a revision needs a label")
	}
	id, err := p.seed(p.Name+"@"+label, p.ID)
	if err != nil {
		return nil, err
	}
	return &Revision{P: p, ID: id, Label: label}, nil
}

// Revisions listet die Revisionen, nach Bezeichnung.
func (p *Package) Revisions() ([]*Revision, error) {
	if err := p.flush(); err != nil {
		return nil, err
	}
	seeds, err := readSeeds(p.Dir)
	if err != nil {
		return nil, err
	}
	var out []*Revision
	for _, s := range seeds {
		if s.Parent == p.ID {
			out = append(out, &Revision{P: p, ID: s.ID, Label: strings.TrimPrefix(s.Name, p.Name+"@")})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return labelLess(out[i].Label, out[j].Label) })
	return out, nil
}

// Revision findet eine Revision nach Bezeichnung.
func (p *Package) Revision(label string) (*Revision, error) {
	revs, err := p.Revisions()
	if err != nil {
		return nil, err
	}
	for _, r := range revs {
		if r.Label == label {
			return r, nil
		}
	}
	return nil, fmt.Errorf("no revision %q", label)
}

// Claim schreibt einen Claim in die Kette der Revision und gibt seine Id zurück.
// An isPartOf claim whose name or path breaks the member-name rule is refused here, so every
// writer (Add*, FromBundle, tool, ray, add-run) refuses what Verify would.
func (r *Revision) Claim(subject, predicate string, object map[string]any) (string, error) {
	if predicate == PartOf {
		if v, ok := object["value"].(map[string]any); ok {
			for _, k := range []string{"name", "path"} {
				if n, ok := v[k]; ok {
					if msg := memberNameProblem(str(n)); msg != "" {
						return "", fmt.Errorf("a %s %s", str(v["role"]), msg)
					}
				}
			}
		}
	}
	return r.P.claim(r.ID, subject, predicate, object)
}

// Seal trägt den Kopf der Revision in die Kette des Pakets ein. Zwischensiegel sind erlaubt; was
// ein Siegel bedeutet, sagt das Profil der Paketart, nicht das Format.
//
// A head is sealed once: when a seal of this revision already names the current head, Seal writes
// nothing and returns that seal's id with an *AlreadySealedError. Two seals at one head attest the
// same state and only leave a consumer asking which one counts (qm-oversight RR-F3: scope tool seals
// itself, and a later scope seal added a second seal at the same head).
func (r *Revision) Seal() (string, error) {
	head, err := r.P.head(r.ID)
	if err != nil {
		return "", err
	}
	seals, err := r.P.Seals()
	if err != nil {
		return "", err
	}
	for _, s := range seals {
		if s.Subject == r.ID && str(s.Object["hash"]) == head {
			return s.ID, &AlreadySealedError{Revision: r.Label, Seal: s.ID, Head: head}
		}
	}
	return r.P.claim(r.P.ID, r.ID, SealPredicate, map[string]any{"hash": head})
}

// AlreadySealedError says the revision's current head is sealed already, and by which seal.
type AlreadySealedError struct {
	Revision, Seal, Head string
}

func (e *AlreadySealedError) Error() string {
	return fmt.Sprintf("revision %s is sealed at its head %s already (seal %s); nothing written", e.Revision, short(e.Head), e.Seal)
}

// Claims listet die Claims einer Revision in Kettenreihenfolge.
func (r *Revision) Claims() ([]ClaimInfo, error) { return r.P.chain(r.ID) }

// Seals listet die verifizierten Siegel des Pakets, in Kettenreihenfolge.
func (p *Package) Seals() ([]ClaimInfo, error) {
	cs, err := p.chain(p.ID)
	if err != nil {
		return nil, err
	}
	var out []ClaimInfo
	for _, c := range cs {
		// Only seals a key in keys/ verifies: an unverified one must neither block the package's own
		// seal nor be returned as the revision's seal (kton-review F1 on #10/#11).
		if c.Predicate == SealPredicate && c.Signer != "" {
			out = append(out, c)
		}
	}
	return out, nil
}

// sealOnce is Seal for a builder: a head that is sealed already is the wanted state, not an error.
// Only `scope seal` reports it (kton-review F2).
func sealOnce(r *Revision) error {
	_, err := r.Seal()
	var already *AlreadySealedError
	if errors.As(err, &already) {
		return nil
	}
	return err
}

// ClaimInfo ist ein gelesener Claim.
type ClaimInfo struct {
	ID        string
	Subject   string
	Predicate string
	Object    map[string]any
	Prev      string
	// Signer is the keyid of a key in the package's keys/ under which the envelope's signature
	// verifies; empty when none does. Not the keyid the envelope declares: that one the signature
	// does not cover (kton-review K1).
	Signer string
	// When is the claim's when as signed (RFC 3339), for display: it says when the signer says it
	// signed, not an order (the chain gives the order).
	When string
}

// --- Bytes -----------------------------------------------------------------------------------------

// PutBlob stores bytes by their content with plankton's blobstore and returns the hash.
func (p *Package) PutBlob(body []byte) (string, error) {
	s, err := blobstore.Open(filepath.Join(p.Dir, BlobDir))
	if err != nil {
		return "", err
	}
	h := core.HashBytes(body)
	if s.Has(h) {
		return h, nil
	}
	return s.Put(body)
}

// Blob reads bytes by hash; the blobstore checks them against it.
func (p *Package) Blob(hash string) ([]byte, error) {
	s, err := blobstore.Open(filepath.Join(p.Dir, BlobDir))
	if err != nil {
		return nil, err
	}
	if !s.Has(hash) {
		return nil, fmt.Errorf("%s is not in the package", hash)
	}
	body, err := os.ReadFile(p.blobPath(hash))
	if err != nil {
		return nil, err
	}
	if got := core.HashBytes(body); got != hash {
		return nil, fmt.Errorf("the bytes for %s have the hash %s", hash, got)
	}
	return body, nil
}

// blobPath is where the blobstore keeps hash (tests use it to damage a blob).
func (p *Package) blobPath(hash string) string {
	hx := strings.TrimPrefix(hash, "sha256:")
	return filepath.Join(p.Dir, BlobDir, hx[:2], hx)
}

// --- Kernel ----------------------------------------------------------------------------------------

func (p *Package) keyID() (string, error) {
	if p.key == nil {
		return "", fmt.Errorf("the package is open read-only")
	}
	return core.KeyIDHex(p.key.Public().(ed25519.PublicKey)), nil
}

func (p *Package) writeKey() error {
	if p.key == nil {
		return nil
	}
	id, _ := p.keyID()
	pub := p.key.Public().(ed25519.PublicKey)
	return os.WriteFile(filepath.Join(p.Dir, KeyDir, id+".pub"), []byte(hex.EncodeToString(pub)), 0o644)
}

// seed öffnet einen Scope, so wie das Cockpit es tut (cockpit scope seed).
func (p *Package) seed(name, parent string) (string, error) {
	keyid, err := p.keyID()
	if err != nil {
		return "", err
	}
	body := map[string]any{
		"scope":   name,
		"genesis": true,
		"by":      "key:" + keyid,
		"when":    p.clock().UTC().Format(time.RFC3339),
	}
	if parent != "" {
		body["parent"] = map[string]any{"hash": parent}
	}
	spec := nclaim.Spec{
		Subject:       []nclaim.SubjectSpec{{URI: "urn:nekton:scope:" + name}},
		PredicateType: nclaim.ScopePredicateType,
		PredicateBody: body,
	}
	return p.addClaim(spec)
}

func (p *Package) claim(scope, subject, predicate string, object map[string]any) (string, error) {
	keyid, err := p.keyID()
	if err != nil {
		return "", err
	}
	prev, err := p.head(scope)
	if err != nil {
		return "", err
	}
	spec := nclaim.Spec{
		Predicate: predicate,
		Object:    object,
		By:        "key:" + keyid,
		When:      p.clock().UTC().Format(time.RFC3339),
		Scope:     scope,
		Prev:      prev,
	}
	if strings.HasPrefix(subject, "sha256:") {
		spec.Subject = []nclaim.SubjectSpec{{Hash: subject}}
	} else {
		spec.Subject = []nclaim.SubjectSpec{{URI: subject}}
	}
	id, err := p.addClaim(spec)
	if err == nil && p.batch != nil {
		p.batch.heads[scope] = id
		p.batch.dirty[scope] = true
	}
	return id, err
}

// addClaim signs spec and writes it, or in a batch queues it (batch.go).
func (p *Package) addClaim(spec nclaim.Spec) (string, error) {
	env, id, err := nclaim.SignWith(spec, p.key)
	if err != nil {
		return "", err
	}
	if p.batch != nil {
		p.batch.envs = append(p.batch.envs, env)
		p.batch.ids = append(p.batch.ids, id)
		return id, nil
	}
	dir := filepath.Join(p.Dir, NektonDir)
	if oneByOne {
		return id, addOne(dir, env, id)
	}
	if err := addAll(dir, []core.Envelope{env}, []string{id}); err != nil {
		return "", err
	}
	return id, nil
}

// AddFoton nimmt einen signierten plankton-Record auf (ein Potential oder einen Lauf).
func (p *Package) AddFoton(env core.Envelope) (string, error) {
	reg, err := pregistry.Open(filepath.Join(p.Dir, PlanktonDir))
	if err != nil {
		return "", err
	}
	id, _, err := reg.Add(env)
	return id, err
}

// head ist der Kopf eines Scopes; bei einem frischen Scope der Seed selbst.
func (p *Package) head(scope string) (string, error) {
	if p.batch != nil {
		if h, ok := p.batch.heads[scope]; ok {
			return h, nil // the claim signed last into this scope, written or not
		}
	}
	if err := p.flush(); err != nil {
		return "", err
	}
	sh, err := nregistry.ScopeHeads(scope, filepath.Join(p.Dir, NektonDir))
	if err != nil {
		return "", err
	}
	heads := sh.Heads
	if !sh.Known {
		return "", fmt.Errorf("no scope %s in the package", scope)
	}
	if sh.Unreadable > 0 || sh.Unresolved > 0 {
		return "", fmt.Errorf("scope %s: %d unreadable lines, %d unresolved claims: its head is not certain", scope, sh.Unreadable, sh.Unresolved)
	}
	if len(heads) != 1 {
		return "", fmt.Errorf("scope %s has %d heads; a revision is written in one line", scope, len(heads))
	}
	return heads[0], nil
}

// chain liest die Claims eines Scopes in Kettenreihenfolge (vom Seed zum Kopf).
func (p *Package) chain(scope string) ([]ClaimInfo, error) {
	if err := p.flush(); err != nil {
		return nil, err
	}
	keys, _ := p.keys() // no keys/: no claim has a verified signer
	// The verified chain is cached by the bytes of the scope's file (chaincache.go).
	file, fileOK := scopeFileDigest(filepath.Join(p.Dir, NektonDir), scope)
	key := chainKey{Scope: scope, File: file, Keys: keysPrint(keys)}
	if fileOK {
		if cs, ok := loadChain(key); ok {
			chainCacheHits.Add(1)
			return cs, nil
		}
	}
	out, err := p.readChain(scope, keys)
	if err != nil || !fileOK {
		return out, err
	}
	// Cached only when the scope is one chain over a whole file, and the file did not change while
	// the chain was read (a writer in between would leave the old chain under the new bytes).
	sh, err := nregistry.ScopeHeads(scope, filepath.Join(p.Dir, NektonDir))
	if after, ok := scopeFileDigest(filepath.Join(p.Dir, NektonDir), scope); err == nil && ok && after == file &&
		len(sh.Heads) == 1 && sh.Unresolved == 0 && sh.Unreadable == 0 && len(out) == sh.ChainLen {
		storeChain(key, sh.Heads[0], out)
	}
	return out, nil
}

// readChain reads a scope's chain from the whole store. A claim's Signer is the smallest keyid of a
// key in keys under which ANY stored line of that claim verifies: a twin (the same payload under
// another signature) neither takes a package signature away nor depends on line order (kton-review
// F2 on #13).
func (p *Package) readChain(scope string, keys []ed25519.PublicKey) ([]ClaimInfo, error) {
	reg, err := nregistry.Open(filepath.Join(p.Dir, NektonDir))
	if err != nil {
		return nil, err
	}
	signer := map[string]string{} // claim id -> smallest verifying package keyid
	byPrev := map[string]ClaimInfo{}
	for _, rec := range reg.Records(0) {
		st, _, err := nclaim.ParseEnvelope(rec.Envelope)
		if err != nil || st.IsSeed() {
			continue
		}
		pr, err := st.ParsePredicate()
		if err != nil || pr.Scope != scope {
			continue
		}
		ci := ClaimInfo{ID: rec.ClaimID, Predicate: pr.Predicate.Key(), Prev: pr.Prev, When: pr.When}
		if len(st.Subject) > 0 {
			ci.Subject = st.Subject[0].Key()
		}
		var body struct {
			Object map[string]any `json:"object"`
		}
		if json.Unmarshal(st.Predicate, &body) == nil {
			ci.Object = body.Object
		}
		for i, ok := range core.VerifiedKeys(rec.Envelope, keys) {
			if id := core.KeyIDHex(keys[i]); ok && (signer[ci.ID] == "" || id < signer[ci.ID]) {
				signer[ci.ID] = id
			}
		}
		byPrev[pr.Prev] = ci
	}
	var out []ClaimInfo
	for cur := scope; ; {
		ci, ok := byPrev[cur]
		if !ok {
			break
		}
		ci.Signer = signer[ci.ID]
		out = append(out, ci)
		cur = ci.ID
	}
	return out, nil
}

type seedInfo struct{ ID, Name, Parent string }

func readSeeds(dir string) ([]seedInfo, error) {
	if _, err := os.Stat(filepath.Join(dir, NektonDir)); err != nil {
		return nil, fmt.Errorf("%s is not a package: %s is missing", dir, NektonDir)
	}
	reg, err := nregistry.Open(filepath.Join(dir, NektonDir))
	if err != nil {
		return nil, err
	}
	var out []seedInfo
	for _, rec := range reg.Records(0) {
		st, _, err := nclaim.ParseEnvelope(rec.Envelope)
		if err != nil || !st.IsSeed() {
			continue
		}
		var body struct {
			Scope  string `json:"scope"`
			Parent *struct {
				Hash string `json:"hash"`
			} `json:"parent"`
		}
		if err := json.Unmarshal(st.Predicate, &body); err != nil {
			continue
		}
		s := seedInfo{ID: rec.ClaimID, Name: body.Scope}
		if body.Parent != nil {
			s.Parent = body.Parent.Hash
		}
		out = append(out, s)
	}
	return out, nil
}

// labelLess orders revision labels: versions under the naming rule by ktonpkg.CompareVersions where
// they are ordered (r10 after r2), everything else as text. Display order only: the latest sealed
// revision is the last sealed one (Sealed), never the largest label.
func labelLess(a, b string) bool {
	va, ea := ktonpkg.ParseVersion(a)
	vb, eb := ktonpkg.ParseVersion(b)
	if ea == nil && eb == nil {
		if c, ok := ktonpkg.CompareVersions(va, vb); ok && c != 0 {
			return c < 0
		}
	}
	return a < b
}
