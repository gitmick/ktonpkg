package scope

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gitmick/ktonpkg"
	"kton.dev/plankton/core"
	pregistry "kton.dev/plankton/registry"
)

func fixedClock() func() time.Time {
	t := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	return func() time.Time { t = t.Add(time.Second); return t }
}

func newKey(t testing.TB) ed25519.PrivateKey {
	t.Helper()
	_, k, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// miniBundle ist ein kleiner Workflow im alten Format: prep kopiert einen Datensatz (Dateiloch),
// count nimmt dessen erste N Zeilen (Parameterloch) — dieselbe Gestalt wie die Raute, nur kürzer.
func miniBundle(t *testing.T) *ktonpkg.Bundle {
	t.Helper()
	dir := t.TempDir()
	b := ktonpkg.New(dir, ktonpkg.KindRay, "mini")
	prep, _ := b.AddFile("steps/prep/prep.sh", []byte("cp data.csv daten.txt\n"))
	count, _ := b.AddFile("steps/count/count.sh", []byte("head -n \"$1\" daten.txt > out.txt\n"))
	if _, err := b.AddFile("testdaten/data.csv", []byte("a\nb\nc\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := b.AddFile("requirements/URS-1.md", []byte("# URS-1\nZählen.\n")); err != nil {
		t.Fatal(err)
	}
	b.Ray.Steps = []ktonpkg.Step{
		{ID: "prep", Label: "Vorbereitung", Rationale: "die Daten übernehmen",
			Protocol: ktonpkg.Protocol{Command: &ktonpkg.Command{Args: "img@sha256:00\n<command-file>"}},
			Inputs: []ktonpkg.Input{
				{Slot: "prep.sh", Path: "steps/prep/prep.sh", Hash: prep, Variable: "command-file"},
				{Slot: "data.csv", From: "hole:data"},
			}, Outputs: []string{"daten.txt"}},
		{ID: "count",
			Protocol: ktonpkg.Protocol{Command: &ktonpkg.Command{Args: "img@sha256:00\n<command-file>\n<n>"}},
			Params:   map[string]string{"n": "hole:n"},
			Inputs: []ktonpkg.Input{
				{Slot: "count.sh", Path: "steps/count/count.sh", Hash: count, Variable: "command-file"},
				{Slot: "daten.txt", From: "upstream:prep:daten.txt"},
			}, Outputs: []string{"out.txt"}},
	}
	b.Ray.Holes = []ktonpkg.Hole{
		{Name: "data", Step: "prep", Slot: "data.csv", Type: ktonpkg.HoleFile, Required: true, Default: "testdaten/data.csv"},
		{Name: "n", Step: "count", Param: "n", Type: ktonpkg.HoleParam, Required: true, Default: "2"},
	}
	b.Requires = []ktonpkg.Requirement{{Kind: "tool", Spectrum: "sha256:" + strings.Repeat("e", 64), Name: "tool"}}
	if err := b.Write(); err != nil {
		t.Fatal(err)
	}
	if p := b.Verify(); len(p) > 0 {
		t.Fatalf("das alte Paket selbst ist nicht in Ordnung: %v", p)
	}
	return b
}

func convert(t *testing.T) (*ktonpkg.Bundle, *Package, *Revision, ed25519.PrivateKey) {
	t.Helper()
	b := miniBundle(t)
	key := newKey(t)
	p, r, err := FromBundle(b, filepath.Join(t.TempDir(), "mini"), "rev-1", key, Options{Clock: fixedClock()})
	if err != nil {
		t.Fatal(err)
	}
	return b, p, r, key
}

func TestFromBundle_TheConvertedPackageIsStructurallySound(t *testing.T) {
	_, p, _, _ := convert(t)
	if problems := p.Verify(); len(problems) > 0 {
		t.Fatalf("Verify: %v", problems)
	}
	again, err := Open(p.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if again.ID != p.ID || again.Name != "mini" {
		t.Fatalf("Open liest ein anderes Paket: %s %q", again.ID, again.Name)
	}
	revs, err := again.Revisions()
	if err != nil || len(revs) != 1 || revs[0].Label != "rev-1" {
		t.Fatalf("eine Revision rev-1 erwartet, bekam %v (%v)", revs, err)
	}
}

// Die Berechnung bleibt dieselbe: der zurückgelesene Ray hat dieselbe Ray-Id und dieselben
// Potentiale wie der ursprüngliche — die Identität wandert mit, sie wird nicht neu erfunden.
func TestFromBundle_TheRayReadBackIsTheSameComputation(t *testing.T) {
	b, p, _, _ := convert(t)
	r, err := p.Revision("rev-1")
	if err != nil {
		t.Fatal(err)
	}
	back, err := r.Ray()
	if err != nil {
		t.Fatal(err)
	}
	want, _ := b.Ray.ID()
	got, err := back.ID()
	if err != nil || got != want {
		t.Fatalf("Ray-Id %s, erwartet %s (%v)", got, want, err)
	}
	for _, s := range b.Ray.Steps {
		w, _ := b.Ray.FotonID(s.ID, nil, nil)
		g, _ := back.FotonID(s.ID, nil, nil)
		if w != g {
			t.Errorf("%s: Potential %s, erwartet %s", s.ID, g, w)
		}
	}
	if s := back.Step("prep"); s.Label != "Vorbereitung" || s.Rationale != "die Daten übernehmen" {
		t.Errorf("Beschriftung und Begründung müssen als Claims mitreisen, bekam %q / %q", s.Label, s.Rationale)
	}
	if h := back.Hole("n"); h == nil || h.Default != "2" {
		t.Errorf("die Vorgabe des Parameterlochs fehlt: %+v", h)
	}
}

// Die lesbare Ansicht ist das gewohnte Ordnerformat; die alte Prüfung besteht sie.
func TestWriteView_IsReadableByTheOldTools(t *testing.T) {
	b, _, r, _ := convert(t)
	dir, err := r.WriteView()
	if err != nil {
		t.Fatal(err)
	}
	view, err := ktonpkg.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if p := view.Verify(); len(p) > 0 {
		t.Fatalf("die Ansicht besteht die Prüfung des alten Formats nicht: %v", p)
	}
	want, _ := b.Ray.ID()
	if got, _ := view.Ray.ID(); got != want {
		t.Fatalf("die Ansicht beschreibt einen anderen Ray: %s gegen %s", got, want)
	}
	if len(view.Requires) != 1 {
		t.Fatalf("die Bedingung fehlt in der Ansicht: %+v", view.Requires)
	}
	if _, err := os.Stat(filepath.Join(dir, "README.md")); err != nil {
		t.Fatal("die Ansicht erklärt sich nicht")
	}
}

// Siegel sind frei: mehrere, auch Zwischensiegel. Was sie bedeuten, entscheidet das Profil.
func TestSeal_AnyNumberOfSealsEachNamingAHeadOfItsRevision(t *testing.T) {
	_, p, r, key := convert(t)
	p.WithSigner(key, Options{Clock: fixedClock()})
	r.P = p
	if _, err := r.Seal(); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Claim(p.ID, Description, map[string]any{"value": "nach dem ersten Siegel"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Seal(); err != nil {
		t.Fatal(err)
	}
	r2, err := p.NewRevision("rev-2")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r2.Seal(); err != nil {
		t.Fatal(err)
	}
	seals, err := p.Seals()
	if err != nil || len(seals) != 3 {
		t.Fatalf("drei Siegel erwartet, bekam %d (%v)", len(seals), err)
	}
	// The same head again: refused, the existing seal named, nothing written (RR-F3).
	id, err := r2.Seal()
	var already *AlreadySealedError
	if !errors.As(err, &already) || id != seals[2].ID || already.Seal != seals[2].ID {
		t.Fatalf("second seal of one head: id %s err %v, want the existing %s", id, err, seals[2].ID)
	}
	if again, _ := p.Seals(); len(again) != 3 {
		t.Fatalf("a refused seal wrote a claim: %d seals", len(again))
	}
	if problems := p.Verify(); len(problems) > 0 {
		t.Fatalf("Verify: %v", problems)
	}
}

func TestVerify_ReportsTamperedBytesAndForeignSignatures(t *testing.T) {
	_, p, r, _ := convert(t)
	claims, _ := r.Claims()
	var blob string
	for _, c := range claims {
		if c.Predicate == PartOf && str(value(c)["role"]) == RoleCode {
			blob = c.Subject
		}
	}
	if err := os.WriteFile(p.blobPath(blob), []byte("etwas anderes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Ein Claim mit einem Schlüssel, der nicht beiliegt.
	stranger := &Package{Dir: p.Dir, ID: p.ID, Name: p.Name, key: newKey(t), clock: fixedClock()}
	if _, err := stranger.claim(r.ID, p.ID, Description, map[string]any{"value": "untergeschoben"}); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(p.Verify(), "\n")
	if !strings.Contains(got, "have the hash") {
		t.Errorf("die veränderten Bytes werden nicht gemeldet:\n%s", got)
	}
	if !strings.Contains(got, "is not signed by any key in the package") {
		t.Errorf("der fremd unterschriebene Claim wird nicht gemeldet:\n%s", got)
	}
}

// Die Ray-Id ist die Id des zusammengesetzten Potentials. Sie hängt an der Berechnung, nicht an
// Uhr, Schlüssel, Paketname oder Revision: zwei Pakete mit demselben Ray haben verschiedene
// Paket-Ids, aber dieselbe Ray-Id.
func TestRayID_IsThePotentialsIdAndIndependentOfThePackage(t *testing.T) {
	b, p1, r1, _ := convert(t)
	later := func() func() time.Time {
		t := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
		return func() time.Time { t = t.Add(time.Minute); return t }
	}()
	p2, r2, err := FromBundle(b, filepath.Join(t.TempDir(), "andere"), "v7", newKey(t), Options{Clock: later})
	if err != nil {
		t.Fatal(err)
	}
	if p1.ID == p2.ID {
		t.Fatalf("verschiedene Pakete sollten verschiedene Paket-Ids haben")
	}
	id1, err := r1.RayID()
	if err != nil {
		t.Fatal(err)
	}
	id2, err := r2.RayID()
	if err != nil {
		t.Fatal(err)
	}
	if id1 != id2 {
		t.Fatalf("Ray-Id %s und %s: dieselbe Berechnung muss dieselbe Ray-Id haben", short(id1), short(id2))
	}
	reg, err := pregistry.Open(filepath.Join(p1.Dir, PlanktonDir))
	if err != nil {
		t.Fatal(err)
	}
	f, ok := reg.Foton(id1)
	if !ok || f.Protocol.Kind != RayKind {
		t.Fatalf("die Ray-Id muss ein Potential der Art %s im Register sein", RayKind)
	}
}

// Das Template-Profil: Templates und Abfragen als Teile einer versiegelten Revision, nach Name
// zurückgelesen, die Bytes gegen ihren Hash geprüft; das Profil steht als Claim, nicht im Seed.
func TestBuildTemplates_TemplatesAndQueriesOfTheSealedRevision(t *testing.T) {
	src := t.TempDir()
	os.MkdirAll(filepath.Join(src, "t"), 0o755)
	os.MkdirAll(filepath.Join(src, "q"), 0o755)
	os.WriteFile(filepath.Join(src, "t", "installed.json"), []byte(`{"name":"installed"}`), 0o644)
	os.WriteFile(filepath.Join(src, "q", "workflows.rq"), []byte("SELECT * WHERE { ?s ?p ?o }"), 0o644)
	p, _, err := BuildTemplates(filepath.Join(t.TempDir(), "vok"), "vokabular", "1",
		filepath.Join(src, "t"), filepath.Join(src, "q"), newKey(t), Options{Clock: fixedClock()})
	if err != nil {
		t.Fatal(err)
	}
	if probs := p.Verify(); len(probs) > 0 {
		t.Fatal(probs)
	}
	r, _, err := p.Sealed()
	if err != nil {
		t.Fatal(err)
	}
	if prof, _ := r.Profile(); prof != ProfileTemplates {
		t.Errorf("Profil %q", prof)
	}
	ts, _ := r.Templates()
	qs, _ := r.Queries()
	if string(ts["installed"]) != `{"name":"installed"}` || !strings.HasPrefix(string(qs["workflows"]), "SELECT") {
		t.Errorf("Templates %v, Abfragen %v", Names(ts), Names(qs))
	}
}

// Everything the ray carries comes back: a step without a command is identified by its tool, and
// what is not identity (verifies, parent, conditions, a hole's description and origin) travels as claims.
func TestRay_RoundTripKeepsToolTraceAndHoleNotes(t *testing.T) {
	b := miniBundle(t)
	urs, _ := b.AddFile("requirements/URS-2.md", []byte("---\nkey: URS-2\n---\n\nReport the count.\n"))
	b.Ray.Steps = append(b.Ray.Steps, ktonpkg.Step{
		ID: "report", Parent: "count", Verifies: []string{urs}, Conditions: []core.Condition{{Kind: "host", Ref: "vm-1/abc"}, {Kind: "session", Ref: "qt-e2e-1"}, {Kind: "network"}},
		Protocol: ktonpkg.Protocol{Tool: "improve.report"},
		Inputs:   []ktonpkg.Input{{Slot: "out.txt", From: "upstream:count:out.txt"}},
		Outputs:  []string{"report.txt"}})
	b.Ray.Holes[0].Description = "the data set"
	b.Ray.Holes[0].FilledBy = "the operator"
	if err := b.Write(); err != nil {
		t.Fatal(err)
	}
	if p := b.Verify(); len(p) > 0 {
		t.Fatalf("the old package itself is not sound: %v", p)
	}
	p, _, err := FromBundle(b, filepath.Join(t.TempDir(), "mini"), "rev-1", newKey(t), Options{Clock: fixedClock()})
	if err != nil {
		t.Fatal(err)
	}
	r, err := p.Revision("rev-1")
	if err != nil {
		t.Fatal(err)
	}
	back, err := r.Ray()
	if err != nil {
		t.Fatal(err)
	}
	want, _ := b.Ray.ID()
	if got, err := back.ID(); err != nil || got != want {
		t.Fatalf("ray id %s, want %s (%v)", got, want, err)
	}
	s := back.Step("report")
	if s == nil || s.Protocol.Tool != "improve.report" || s.Protocol.Command != nil {
		t.Fatalf("the tool must come back as the step's protocol: %+v", s)
	}
	if w, _ := b.Ray.FotonID("report", nil, nil); func() string { g, _ := back.FotonID("report", nil, nil); return g }() != w {
		t.Errorf("report: potential differs from the original")
	}
	if s.Parent != "count" || len(s.Verifies) != 1 || s.Verifies[0] != urs {
		t.Errorf("parent and verifies must travel: parent %q, verifies %v", s.Parent, s.Verifies)
	}
	if fmt.Sprint(s.Conditions) != "[{host vm-1/abc} {session qt-e2e-1} {network }]" {
		t.Errorf("the declared conditions must travel: %v", s.Conditions)
	}
	if h := back.Hole("data"); h == nil || h.Description != "the data set" || h.FilledBy != "the operator" {
		t.Errorf("the hole's description and origin must travel: %+v", h)
	}
}

// Converting into an existing package of the same name adds a revision instead of refusing, as
// BuildVerticle and BuildTool do: a changed normaliser is a new revision of the same package.
func TestFromBundle_AnExistingPackageGetsANewRevision(t *testing.T) {
	b := miniBundle(t)
	dir := filepath.Join(t.TempDir(), "mini")
	key := newKey(t)
	p1, _, err := FromBundle(b, dir, "v1", key, Options{Clock: fixedClock()})
	if err != nil {
		t.Fatal(err)
	}
	p2, r2, err := FromBundle(b, dir, "v2", key, Options{Clock: fixedClock()})
	if err != nil {
		t.Fatal(err)
	}
	if p2.ID != p1.ID || r2.Label != "v2" {
		t.Fatalf("package %s rev %s, want package %s rev v2", p2.ID, r2.Label, p1.ID)
	}
	if probs := p2.Verify(); len(probs) > 0 {
		t.Fatal(probs)
	}
	if _, _, err := FromBundle(b, dir, "v2", key, Options{Clock: fixedClock()}); err == nil {
		t.Fatal("a second v2 must be refused")
	}
}

// Verify's reasons are shown to users verbatim (package.check refusals): English, no German left.
func TestVerify_ReasonsAreEnglish(t *testing.T) {
	_, p, r, _ := convert(t)
	var blob string
	cs, _ := r.Claims()
	for _, c := range cs {
		if c.Predicate == PartOf && str(value(c)["role"]) == RoleCode {
			blob = c.Subject
		}
	}
	if err := os.WriteFile(p.blobPath(blob), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stranger := &Package{Dir: p.Dir, ID: p.ID, Name: p.Name, key: newKey(t), clock: fixedClock()}
	if _, err := stranger.claim(r.ID, p.ID, Description, map[string]any{"value": "x"}); err != nil {
		t.Fatal(err)
	}
	got := p.Verify()
	if len(got) == 0 {
		t.Fatal("tampered package verifies")
	}
	german := regexp.MustCompile(`[äöüß]|\b(der|die|das|ist|nicht|kein|keine|liegt|nennt|fehlt|Paket|Schlüssel)\b`)
	for _, m := range got {
		if german.MatchString(m) {
			t.Errorf("German reason: %s", m)
		}
	}
}

// A seal no key in keys/ verifies is not a seal: it neither blocks the package's own seal nor counts
// as one (kton-review F1).
func TestSeal_AnUnverifiedSealNeitherBlocksNorCounts(t *testing.T) {
	_, p, r, key := convert(t)
	keysDir := filepath.Join(p.Dir, "keys")
	before := map[string]bool{}
	ents, _ := os.ReadDir(keysDir)
	for _, e := range ents {
		before[e.Name()] = true
	}
	_, foreign, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	p.WithSigner(foreign, Options{Clock: fixedClock()})
	r.P = p
	if _, err := r.Seal(); err != nil {
		t.Fatal(err)
	}
	ents, _ = os.ReadDir(keysDir)
	removed := 0
	for _, e := range ents {
		if !before[e.Name()] {
			if err := os.Remove(filepath.Join(keysDir, e.Name())); err != nil {
				t.Fatal(err)
			}
			removed++
		}
	}
	if removed != 1 {
		t.Fatalf("expected the foreign key's file in keys/, removed %d", removed)
	}
	if seals, _ := p.Seals(); len(seals) != 0 {
		t.Fatalf("the unverified seal counts: %v", seals)
	}
	p.WithSigner(key, Options{Clock: fixedClock()})
	r.P = p
	id, err := r.Seal()
	if err != nil {
		t.Fatalf("the package's own seal was refused: %v", err)
	}
	seals, _ := p.Seals()
	if len(seals) != 1 || seals[0].ID != id || seals[0].Signer == "" {
		t.Fatalf("seals %v, want only the own seal %s", seals, id)
	}
	if got, ci, err := p.Sealed(); err != nil || got.ID != r.ID || ci.ID != id {
		t.Fatalf("Sealed: %v %v (%v)", got, ci.ID, err)
	}
}

// A builder that meets its head sealed already has what it wants (kton-review F2).
func TestSealOnce_AnAlreadySealedHeadIsDone(t *testing.T) {
	_, p, r, key := convert(t)
	p.WithSigner(key, Options{Clock: fixedClock()})
	r.P = p
	if err := sealOnce(r); err != nil {
		t.Fatal(err)
	}
	if err := sealOnce(r); err != nil {
		t.Fatalf("second sealOnce: %v", err)
	}
	if _, err := r.Seal(); err == nil {
		t.Fatal("Seal itself must still report the sealed head")
	}
	if seals, _ := p.Seals(); len(seals) != 1 {
		t.Fatalf("%d seals, want 1", len(seals))
	}
}

// A malformed declared condition is refused when the ray is written into a revision.
func TestRay_AMalformedConditionIsRefused(t *testing.T) {
	b := miniBundle(t)
	b.Ray.Steps[0].Conditions = []core.Condition{{Ref: "vm-1"}}
	if p := b.Verify(); len(p) == 0 {
		t.Fatal("Verify let a condition without a kind pass")
	}
	if err := b.Write(); err != nil {
		t.Fatal(err)
	}
	_, _, err := FromBundle(b, filepath.Join(t.TempDir(), "mini"), "rev-1", newKey(t), Options{Clock: fixedClock()})
	if err == nil || !strings.Contains(err.Error(), "has no kind") {
		t.Fatalf("want a refusal of the condition, got %v", err)
	}
}
