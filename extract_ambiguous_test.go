package ktonpkg

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// exe baut eine Ausführung für die Herkunftstests: Code ist der Name selbst.
func exe(id string, ins, outs []ExecFile) Execution {
	code := ExecFile{Slot: id + ".sh", Hash: HashOf([]byte("code " + id))}
	return Execution{ID: "sha256:" + id, Name: id, Inputs: append(ins, code), Outputs: outs,
		CommandFile: code.Slot, Command: []string{"sh", code.Slot}}
}

func edgeOf(p *Proposal, step, slot string) (string, bool) {
	for _, s := range p.Steps {
		if s.ID == step {
			for _, in := range s.Inputs {
				if in.Slot == slot {
					return in.Upstream, true
				}
			}
		}
	}
	return "", false
}

// Leere Bytes verbinden nichts: ein Step, der eine leere Datei liest, hängt nicht an dem, der
// irgendwo eine leere Datei geschrieben hat.
func TestPropose_EmptyContentLinksNothing(t *testing.T) {
	empty := HashOf(nil)
	p, err := Propose([]Execution{
		exe("publish", nil, []ExecFile{{"log.txt", empty}}),
		exe("render", []ExecFile{{"notes.txt", empty}}, []ExecFile{{"out.pdf", HashOf([]byte("pdf"))}}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Runs) != 2 || len(p.Ambiguous) != 0 {
		t.Fatalf("zwei getrennte Läufe ohne Mehrdeutigkeit erwartet: %+v / %+v", p.Runs, p.Ambiguous)
	}
	if up, _ := edgeOf(p, "render", "notes.txt"); up != "" {
		t.Fatalf("notes.txt hängt an %s", up)
	}
}

// Zwei Ausführungen, die nichts miteinander zu tun haben, schreiben denselben Kopf; ein dritte liest
// ihn. Propose wählt keinen der beiden, meldet die Eingabe, und Extract extrahiert nicht — bis ein
// Link es entscheidet.
func TestPropose_TwoProducersAreAmbiguousUntilALinkDecides(t *testing.T) {
	header := HashOf([]byte("% common header\n"))
	execs := []Execution{
		exe("s00-publish", nil, []ExecFile{{"header.tex", header}}),
		exe("s01-publish", nil, []ExecFile{{"header.tex", header}, {"other.txt", HashOf([]byte("x"))}}),
		exe("render", []ExecFile{{"header.tex", header}}, []ExecFile{{"out.pdf", HashOf([]byte("pdf"))}}),
	}
	p, err := Propose(execs)
	if err != nil {
		t.Fatal(err)
	}
	want := []Ambiguity{{Step: "render", Run: p.Ambiguous[0].Run, Execution: "sha256:render", Slot: "header.tex",
		Hash: header, Producers: []string{"sha256:s00-publish", "sha256:s01-publish"}}}
	if !reflect.DeepEqual(p.Ambiguous, want) {
		t.Fatalf("Ambiguous = %+v", p.Ambiguous)
	}
	if up, _ := edgeOf(p, "render", "header.tex"); up != "" || len(p.Runs) != 3 {
		t.Fatalf("keine Kante erwartet, bekam %q und %d Läufe", up, len(p.Runs))
	}
	_, err = Extract(p, execs, Choice{Name: "x", Reference: p.Ambiguous[0].Run}, fetchFrom(nil), filepath.Join(t.TempDir(), "x"))
	if err == nil || !strings.Contains(err.Error(), "render/header.tex") {
		t.Fatalf("Extract muss die Mehrdeutigkeit nennen und ablehnen: %v", err)
	}

	// von außen
	p, err = ProposeWith(execs, []Link{{Consumer: "sha256:render", Slot: "header.tex"}})
	if err != nil || len(p.Ambiguous) != 0 || len(p.Runs) != 3 {
		t.Fatalf("von außen: %v %+v %d", err, p.Ambiguous, len(p.Runs))
	}
	// aus s01-publish
	p, err = ProposeWith(execs, []Link{{Consumer: "sha256:render", Slot: "header.tex", Producer: "sha256:s01-publish"}})
	if err != nil || len(p.Ambiguous) != 0 || len(p.Runs) != 2 {
		t.Fatalf("aus s01: %v %+v %d", err, p.Ambiguous, len(p.Runs))
	}
	if up, _ := edgeOf(p, "render", "header.tex"); up != "s01-publish:header.tex" {
		t.Fatalf("Kante %q", up)
	}
}

// Ein Link schneidet auch eine eindeutige Kante (kton-cockpit --cut).
func TestProposeWith_ALinkCutsASoleProducer(t *testing.T) {
	cfg := HashOf([]byte("config"))
	execs := []Execution{
		exe("s00-publish", nil, []ExecFile{{"config.yml", cfg}}),
		exe("render", []ExecFile{{"config.yml", cfg}}, []ExecFile{{"out.pdf", HashOf([]byte("pdf"))}}),
	}
	p, _ := Propose(execs)
	if up, _ := edgeOf(p, "render", "config.yml"); up != "s00-publish:config.yml" {
		t.Fatalf("ohne Link: %q", up)
	}
	p, err := ProposeWith(execs, []Link{{Consumer: "sha256:render", Slot: "config.yml"}})
	if err != nil {
		t.Fatal(err)
	}
	if up, _ := edgeOf(p, "render", "config.yml"); up != "" || len(p.Runs) != 2 {
		t.Fatalf("mit Link: %q, %d Läufe", up, len(p.Runs))
	}
}

// Von mehreren Erzeugern gilt der eine, mit dem der Verbraucher über eindeutige Kanten schon
// verbunden ist; ein Fremder mit denselben Bytes ändert daran nichts.
func TestPropose_TheProducerInTheSameRunWins(t *testing.T) {
	header := HashOf([]byte("% common header\n"))
	body := HashOf([]byte("body"))
	p, err := Propose([]Execution{
		exe("prepare", nil, []ExecFile{{"body.tex", body}, {"header.tex", header}}),
		exe("elsewhere", nil, []ExecFile{{"header.tex", header}}),
		exe("render", []ExecFile{{"body.tex", body}, {"header.tex", header}}, []ExecFile{{"out.pdf", HashOf([]byte("pdf"))}}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Ambiguous) != 0 {
		t.Fatalf("Ambiguous = %+v", p.Ambiguous)
	}
	if up, _ := edgeOf(p, "render", "header.tex"); up != "prepare:header.tex" {
		t.Fatalf("Kante %q", up)
	}
}

func TestProposeWith_RefusesLinksThatAreNotFacts(t *testing.T) {
	h := HashOf([]byte("h"))
	execs := []Execution{
		exe("a", nil, []ExecFile{{"h.txt", h}}),
		exe("b", []ExecFile{{"h.txt", h}}, []ExecFile{{"o.txt", HashOf([]byte("o"))}}),
	}
	for name, l := range map[string][]Link{
		"unknown consumer": {{Consumer: "sha256:z", Slot: "h.txt"}},
		"unknown slot":     {{Consumer: "sha256:b", Slot: "nope"}},
		"not the producer": {{Consumer: "sha256:b", Slot: "h.txt", Producer: "sha256:b"}},
		"unknown producer": {{Consumer: "sha256:b", Slot: "h.txt", Producer: "sha256:z"}},
		"decided twice":    {{Consumer: "sha256:b", Slot: "h.txt"}, {Consumer: "sha256:b", Slot: "h.txt", Producer: "sha256:a"}},
	} {
		if _, err := ProposeWith(execs, l); err == nil {
			t.Errorf("%s: angenommen", name)
		}
	}
}
