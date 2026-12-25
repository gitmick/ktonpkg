package scope

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func TestWhen_PathsSayWhichFiles(t *testing.T) {
	var cases struct {
		Match []struct {
			Pattern, Path string
			Applies       bool
		}
		Lists []struct {
			Paths   []string
			Path    string
			Applies bool
		}
		Refused []string
	}
	b, err := os.ReadFile("testdata/paths.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &cases); err != nil || len(cases.Match) == 0 || len(cases.Refused) == 0 {
		t.Fatalf("cases: %v", err)
	}
	for _, c := range cases.Match {
		w := When{Kind: KindFile, Paths: []string{c.Pattern}}
		if msgs := w.pathsProblems(); len(msgs) > 0 {
			t.Errorf("%q is refused: %v", c.Pattern, msgs)
		}
		if got := w.MatchesPath(c.Path); got != c.Applies {
			t.Errorf("%q on %q: %v, want %v", c.Pattern, c.Path, got, c.Applies)
		}
	}
	if len(cases.Lists) == 0 {
		t.Error("no cases for lists")
	}
	for _, c := range cases.Lists {
		if got := (When{Kind: KindFile, Paths: c.Paths}).MatchesPath(c.Path); got != c.Applies {
			t.Errorf("%q on %q: %v, want %v", c.Paths, c.Path, got, c.Applies)
		}
	}
	for _, p := range cases.Refused {
		w := When{Kind: KindFile, Paths: []string{p}}
		if len(w.pathsProblems()) == 0 {
			t.Errorf("the pattern %q must be refused", p)
		}
		if w.MatchesPath("a") || w.MatchesPath("a.R") {
			t.Errorf("the refused pattern %q applies to a file", p)
		}
	}
}

func TestWhen_WithoutPathsIsEveryFile(t *testing.T) {
	if !(When{Kind: KindFile}).MatchesPath("any/where.txt") {
		t.Error("a file when without paths applies to every file")
	}
	if (When{Kind: KindFile, Paths: []string{"*.R", "*.csv"}}).MatchesPath("a.txt") || !(When{Kind: KindFile, Paths: []string{"*.R", "*.csv"}}).MatchesPath("a.csv") {
		t.Error("one of the patterns has to match")
	}
	if (When{Kind: "claim"}).MatchesPath("a.txt") {
		t.Error("a claim when applies to no file")
	}
}

// A pattern comes from a package; it must not make a host slow.
func TestWhen_ManyWildcardsStayFast(t *testing.T) {
	w := When{Kind: KindFile, Paths: []string{strings.Repeat("**/", 200) + strings.Repeat("a*", 200) + "z"}}
	start := time.Now()
	if w.MatchesPath(strings.Repeat("a/", 500) + strings.Repeat("a", 2000)) {
		t.Error("must not match")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("took %s", d)
	}
}

func TestBuild_TheFileKind(t *testing.T) {
	block := func(accepts string) map[string]string {
		return map[string]string{"ui/blocks/text.json": `{"viewer":"preview","accepts":[` + accepts + `]}`}
	}
	comp := map[string]string{"ui/compositions/story.json": `{"kind":"view","subject":{"kind":"file","paths":["*.R"]},
		"parts":[{"id":"card","blocks":[{"use":"table","query":"card","params":{"item":"subject.iri"}}]}]}`}
	for _, ok := range []map[string]string{block(`{"kind":"file"}`), block(`{"kind":"file","paths":["*.R","data/**/*.csv"]}`), comp} {
		if _, err := buildUI(t, ok); err != nil {
			t.Errorf("must build: %v", err)
		}
	}
	for _, c := range []struct {
		name string
		edit map[string]string
		want string
	}{
		{"a type on a file", block(`{"kind":"file","type":"nk:document"}`), "kind file has no type"},
		{"paths on a claim", block(`{"kind":"claim","paths":["*.R"]}`), "paths belong to kind file, not claim"},
		{"a bad pattern", block(`{"kind":"file","paths":["*.R","../x"]}`), `paths[1] "../x" is not a clean path`},
		{"a slot that is not about files", map[string]string{"ui/tile.json": `{"slot":"review-view","label":"x","viewer":"preview","when":{"kind":"file"}}`}, "slot review-view is not about a file"},
	} {
		if _, err := buildUI(t, c.edit); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want a refusal with %q, got %v", c.name, c.want, err)
		}
	}
}

// Every slot but the four about files refuses a when of kind file (kton-review, PR 28).
func TestBuild_OnlyTheFileSlotsTakeAFile(t *testing.T) {
	for _, s := range Slots {
		t.Run(s, func(t *testing.T) {
			t.Parallel()
			_, err := buildUI(t, map[string]string{"ui/tile.json": `{"slot":"` + s + `","label":"x","when":{"kind":"file"}}`})
			refused := err != nil && strings.Contains(err.Error(), "slot "+s+" is not about a file")
			if refused == has([]string{"explorer-item", "editor-action", "panel-view", "drop-target"}, s) {
				t.Errorf("refused %v: %v", refused, err)
			}
		})
	}
}

func TestCompose_AFileIsTheSubject(t *testing.T) {
	r, err := buildUI(t, map[string]string{
		"queries/story.rq": "SELECT ?s WHERE { ?s ?p $file ; ?q $path ; ?r $hash }\n",
		"ui/compositions/story.json": `{"kind":"view","subject":{"kind":"file"},"parts":[{"id":"s","blocks":[{"id":"q","use":"table","query":"story",
			"params":{"file":"subject.iri","path":"subject.path","hash":"subject.id"}}]}]}`})
	if err != nil {
		t.Fatal(err)
	}
	hash := strings.Repeat("a", 64)
	compose := func(s Subject) (*Composed, error) {
		c, _, err := Compose(ComposeRequest{Package: "render", Composition: "story", Subject: s, Packages: map[string]*Revision{"render": r}})
		return c, err
	}
	good := Subject{Kind: KindFile, Path: "scripts/a.R", ID: "sha256:" + hash}
	c, err := compose(good)
	if err != nil {
		t.Fatal(err)
	}
	u := useByKey(c, "s#q")
	if u == nil || u.Params["file"] != (Term{Type: "uri", Value: "https://kton.dev/o/" + hash}) ||
		u.Params["path"].Value != "scripts/a.R" || u.Params["hash"].Value != good.ID || u.Ask == "" {
		t.Fatalf("the file is not bound: %+v", u)
	}
	if c.Subject.IRI != "https://kton.dev/o/"+hash || c.Subject.Path != "scripts/a.R" {
		t.Fatalf("subject: %+v", c.Subject)
	}
	edit := func(f func(*Subject)) Subject { s := good; f(&s); return s }
	for name, s := range map[string]Subject{
		"no path":            edit(func(s *Subject) { s.Path = "" }),
		"a path outside":     edit(func(s *Subject) { s.Path = "../a.R" }),
		"no hash":            edit(func(s *Subject) { s.ID = "" }),
		"a type":             edit(func(s *Subject) { s.Type = "nk:document" }),
		"another node's iri": edit(func(s *Subject) { s.IRI = "https://kton.dev/doc/1" }),
		"a path on no file":  {IRI: "https://kton.dev/doc/1", Path: "a.R"},
		"a path on a claim":  {IRI: "https://kton.dev/doc/1", Kind: "claim", Path: "a.R"},
	} {
		if _, err := compose(s); err == nil || !strings.HasPrefix(err.Error(), "subject") && !strings.Contains(err.Error(), "file") {
			t.Errorf("%s: want a refusal, got %v", name, err)
		}
	}
	if _, err := compose(edit(func(s *Subject) { s.IRI = "https://kton.dev/o/" + hash })); err != nil {
		t.Errorf("the right iri must be taken: %v", err)
	}
	if _, err := compose(Subject{IRI: "https://kton.dev/doc/1", ID: good.ID}); err == nil || !strings.Contains(err.Error(), "subject.path is not known") {
		t.Errorf("subject.path without a file: %v", err)
	}
}
