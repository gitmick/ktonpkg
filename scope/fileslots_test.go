package scope

import (
	"encoding/json"
	"strings"
	"testing"
)

const baseOnAct = `{"intent":"host","id":"base-on","kind":"plain","holes":{"file":"subject.path"}}`

// slotFiles is a package with an entry in each of the five slots: marks from a query and from a host source,
// one act in the Explorer, the editor and a drop, a story beside the editor, and a setup step.
func slotFiles(edit map[string]string) map[string]string {
	files := map[string]string{
		"queries/marks.rq":    "SELECT ?path ?badge ?tooltip WHERE { ?f <https://kton.dev/v/path> ?path ; <https://kton.dev/v/by> $me ; <https://kton.dev/v/badge> ?badge }\n",
		"ui/host/files.json":  `{"format":"rows","columns":["path","badge","colour","tooltip"]}`,
		"ui/host/checks.json": `{"format":"rows","columns":["problem","detail"],"read":["open","afterAct"]}`,
		"ui/marks.json":       `{"slot":"explorer-item","label":"Recorded","when":{"kind":"file"},"query":"marks","inputs":{"me":"identity.name"}}`,
		"ui/marks-local.json": `{"slot":"explorer-item","label":"Checked out","when":{"kind":"file","paths":["scripts/**"]},"source":{"host":"files"}}`,
		"ui/base-menu.json":   `{"slot":"explorer-item","label":"Base on this step","when":{"kind":"file","paths":["*.R","*.csv"]},"act":` + baseOnAct + `}`,
		"ui/base-editor.json": `{"slot":"editor-action","label":"Base on this step","when":{"kind":"file","paths":["*.R"]},"act":` + baseOnAct + `}`,
		"ui/base-drop.json":   `{"slot":"drop-target","label":"Base on this step","when":{"kind":"file","paths":["*.csv"]},"accepts":["file"],"act":` + strings.Replace(baseOnAct, "subject.path", "drop.value", 1) + `}`,
		"ui/fetch-drop.json":  `{"slot":"drop-target","label":"Take in","accepts":["link","outside-file"],"act":{"intent":"host","id":"take-in","kind":"terminal","holes":{"from":"drop.value","into":"data"}}}`,
		"ui/story.json":       `{"slot":"panel-view","label":"Story","when":{"kind":"file"},"composition":"story"}`,
		"ui/setup.json":       `{"slot":"setup-step","label":"R is recorded","order":1,"source":{"host":"checks"},"act":{"intent":"host","id":"install-shim","kind":"plain","confirm":true}}`,
		"ui/compositions/story.json": `{"kind":"view","subject":{"kind":"file"},
			"parts":[{"id":"card","blocks":[{"use":"table","query":"card","params":{"item":"subject.iri"}}]}]}`,
	}
	for k, v := range edit {
		files[k] = v
	}
	return files
}

func TestFileSlots_APackageWithAllFiveBuilds(t *testing.T) {
	r, err := buildUI(t, slotFiles(nil))
	if err != nil {
		t.Fatal(err)
	}
	ui, err := r.UIEntries()
	if err != nil {
		t.Fatal(err)
	}
	// What a host reads: the entry as JSON (cockpit ui list), with the act by id and no command.
	b, _ := json.Marshal(ui["base-menu"])
	if want := `{"slot":"explorer-item","label":"Base on this step","when":{"kind":"file","paths":["*.R","*.csv"]},"act":{"intent":"host","id":"base-on","kind":"plain","holes":{"file":"subject.path"}}}`; string(b) != want {
		t.Errorf("the entry reads back as\n%s, want\n%s", b, want)
	}
	if e := ui["setup"]; e.Source == nil || e.Source.Host != "checks" || e.Act.ID != "install-shim" || !e.Act.Confirm {
		t.Errorf("setup: %+v", e)
	}
	if e := ui["fetch-drop"]; strings.Join(e.Accepts, " ") != "link outside-file" {
		t.Errorf("accepts: %+v", e)
	}
	if probs := r.P.Verify(); len(probs) > 0 {
		t.Fatalf("Verify: %v", probs)
	}
}

func TestFileSlots_Refusals(t *testing.T) {
	// in is one entry of slotFiles with old replaced by new.
	in := func(file, old, new string) map[string]string {
		f := slotFiles(nil)[file]
		if !strings.Contains(f, old) {
			t.Fatalf("%s has no %q", file, old)
		}
		return slotFiles(map[string]string{file: strings.Replace(f, old, new, 1)})
	}
	for _, c := range []struct {
		name string
		edit map[string]string
		want string
	}{
		{"marks about a claim", in("ui/marks.json", `"kind":"file"`, `"kind":"claim"`), "slot explorer-item needs when with kind file"},
		{"explorer-item without when", in("ui/marks.json", `"when":{"kind":"file"},`, ``), "slot explorer-item needs when with kind file"},
		{"explorer-item with nothing", in("ui/marks-local.json", `,"source":{"host":"files"}`, ``), "needs one of query, source (its marks) or act"},
		{"marks and an act", in("ui/marks-local.json", `"source"`, `"act":`+baseOnAct+`,"source"`), "needs one of query, source (its marks) or act"},
		{"marks without a badge", in("queries/marks.rq", "?path ?badge ?tooltip", "?path ?tooltip"), `the query "marks" does not project ?badge`},
		{"marks asked per file", in("ui/marks.json", "identity.name", "subject.path"), "it is not asked per file"},
		{"marks from a source without path", in("ui/host/files.json", `"path",`, ``), `the host source "files" has no column path`},
		{"marks from a text source", slotFiles(map[string]string{"ui/host/files.json": `{"format":"text"}`}), `the host source "files" is not a rows source`},
		{"marks from no source", in("ui/marks-local.json", `"host":"files"`, `"host":"nosuch"`), `the host source "nosuch" is not in the package`},
		{"explorer-item with a viewer", in("ui/marks.json", `"query"`, `"viewer":"preview","query"`), "slot explorer-item takes no viewer"},
		{"editor-action without an act", in("ui/base-editor.json", `,"act":`+baseOnAct, ``), "slot editor-action needs an act"},
		{"editor-action with a query", in("ui/base-editor.json", `"act"`, `"query":"count","act"`), "slot editor-action takes no query"},
		{"an act that signs", in("ui/base-editor.json", `"intent":"host"`, `"intent":"sign"`), `intent "sign" is not host`},
		{"an act with a control", in("ui/base-editor.json", `"id":"base-on"`, `"id":"base-on","control":"confirm"`), "names no control, ray, from or fields"},
		{"an act with a command", in("ui/base-editor.json", `"id":"base-on"`, `"id":"base-on","argv":["sh"]`), `unknown field "argv"`},
		{"an act with a label", in("ui/base-editor.json", `"id":"base-on"`, `"id":"base-on","label":"x"`), "the entry's label is what it is called"},
		{"an act without an id", in("ui/base-editor.json", `"id":"base-on",`, ``), "act: needs an id"},
		{"an act id with a slash", in("ui/base-editor.json", `"id":"base-on"`, `"id":"a/b"`), `the id "a/b" has a / or a space`},
		{"an act of no kind", in("ui/base-editor.json", `"kind":"plain",`, ``), `kind "" is not one of plain, terminal`},
		{"an act on rows", in("ui/base-editor.json", `"id":"base-on"`, `"id":"base-on","when":{"column":"a","in":["b"]}`), "when picks rows"},
		{"a hole from a row", in("ui/base-editor.json", `subject.path`, `row.path`), `hole file: "row.path" is not a value here`},
		{"a hole a file does not have", in("ui/base-editor.json", `subject.path`, `subject.claim`), `hole file: "subject.claim" is not a value here`},
		{"a drop's value outside a drop", in("ui/base-editor.json", `subject.path`, `drop.value`), `hole file: "drop.value" is not a value here`},
		{"panel-view without a view", in("ui/story.json", `,"composition":"story"`, ``), "slot panel-view needs a viewer or composition"},
		{"panel-view about a claim", in("ui/story.json", `"kind":"file"`, `"kind":"claim"`), "slot panel-view needs when with kind file"},
		{"panel-view of a claim's composition", in("ui/compositions/story.json", `"kind":"file"`, `"kind":"claim"`), `the composition "story" is about a claim`},
		{"panel-view with an act", in("ui/story.json", `"composition"`, `"act":`+baseOnAct+`,"composition"`), "slot panel-view takes no act"},
		{"setup-step without a fix", in("ui/setup.json", `,"act":{"intent":"host","id":"install-shim","kind":"plain","confirm":true}`, ``), "needs a source (its check) and an act (its fix)"},
		{"setup-step without a check", in("ui/setup.json", `"source":{"host":"checks"},`, ``), "needs a source (its check) and an act (its fix)"},
		{"setup-step whose check names no problem", in("ui/host/checks.json", `"problem",`, ``), `the host source "checks" has no column problem`},
		{"setup-step on a file", in("ui/setup.json", `"order":1`, `"when":{"kind":"file"}`), "slot setup-step takes no when"},
		{"setup-step with a hole from a file", in("ui/setup.json", `"confirm":true`, `"holes":{"f":"subject.path"}`), `"subject.path" is not a value here (a literal)`},
		{"a drop that accepts nothing", in("ui/fetch-drop.json", `["link","outside-file"]`, `[]`), "slot drop-target accepts nothing"},
		{"a drop of something else", in("ui/fetch-drop.json", `"link"`, `"mail"`), `accepts "mail", which is not one of file, outside-file, link`},
		{"a drop accepted twice", in("ui/fetch-drop.json", `"outside-file"`, `"link"`), "accepts link twice"},
		{"a drop without an act", slotFiles(map[string]string{"ui/fetch-drop.json": `{"slot":"drop-target","label":"x","accepts":["link"]}`}), "slot drop-target needs an act"},
		{"a drop from outside with when", in("ui/fetch-drop.json", `"accepts"`, `"when":{"kind":"file"},"accepts"`), "with file in accepts"},
		{"a link has no path in the checkout", in("ui/fetch-drop.json", `drop.value`, `subject.path`), `"subject.path" is not a value here`},
		{"a drop as the only way", in("ui/base-drop.json", `"id":"base-on"`, `"id":"other"`), `a drop is never the only way: no explorer-item or editor-action entry names the act "other"`},
		{"a drop of more files than the menu", in("ui/base-drop.json", `"when":{"kind":"file","paths":["*.csv"]},`, ``), "accepts every file, but"},
		{"a drop of other files than the menu", in("ui/base-drop.json", `*.csv`, `*.lst`), `accepts "*.lst", which no explorer-item or editor-action entry`},
		{"one id, two kinds", in("ui/base-editor.json", `"kind":"plain"`, `"kind":"terminal"`), `the host act "base-on" is declared differently`},
		{"one id, other holes", in("ui/base-editor.json", `{"file":"subject.path"}`, `{"path":"subject.path"}`), `the host act "base-on" is declared differently`},
		{"one id, in an entry and a composition", slotFiles(map[string]string{"ui/compositions/list.json": `{"kind":"view","parts":[{"id":"l","blocks":[{"use":"table","query":"items","params":{"doc":"subject.iri","status":"subject.iri"},
			"acts":[{"intent":"host","id":"base-on","label":"Base on","kind":"terminal","holes":{"file":"row.item"}}]}]}]}`}), `the host act "base-on" is declared differently`},
		{"an act in an old slot", slotFiles(map[string]string{"ui/tile.json": `{"slot":"home-tile","label":"x","query":"count","act":` + baseOnAct + `}`}), "slot home-tile takes no act"},
		{"a source in an old slot", slotFiles(map[string]string{"ui/tile.json": `{"slot":"home-tile","label":"x","query":"count","source":{"host":"files"}}`}), "slot home-tile takes no source"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if _, err := buildUI(t, c.edit); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want a refusal with %q, got %v", c.want, err)
			}
		})
	}
}

// The same act may also stand on the rows of a composition: other hole sources and a label, one mapping.
func TestFileSlots_AnActMayAlsoStandOnRows(t *testing.T) {
	if _, err := buildUI(t, slotFiles(map[string]string{"ui/compositions/list.json": `{"kind":"view","parts":[{"id":"l","blocks":[{"use":"table","query":"items",
		"params":{"doc":"subject.iri","status":"subject.iri"},
		"acts":[{"intent":"host","id":"base-on","label":"Base on","kind":"plain","holes":{"file":"row.item"}}]}]}]}`})); err != nil {
		t.Fatal(err)
	}
}

// The example at DropValue: one act, one entry per kind of drop, a literal hole that says which.
func TestFileSlots_OneEntryPerKindOfDrop(t *testing.T) {
	entry := func(accepts, kind string) string {
		return `{"slot":"drop-target","label":"Take in","accepts":["` + accepts + `"],
			"act":{"intent":"host","id":"take-in","kind":"plain","holes":{"from":"drop.value","kind":"` + kind + `"}}}`
	}
	r, err := buildUI(t, slotFiles(map[string]string{"ui/fetch-drop.json": entry("link", "link"), "ui/fetch-file.json": entry("outside-file", "file")}))
	if err != nil {
		t.Fatal(err)
	}
	ui, _ := r.UIEntries()
	if ui["fetch-drop"].Act.Holes["kind"] != "link" || ui["fetch-file"].Act.Holes["kind"] != "file" {
		t.Errorf("the literal holes: %v, %v", ui["fetch-drop"].Act, ui["fetch-file"].Act)
	}
}

// kton-review on PR 29: the entry beside a drop has to do the same, not only name the same act.
func TestFileSlots_ADropDoesWhatTheMenuDoes(t *testing.T) {
	in := func(file, old, new string) map[string]string {
		f := slotFiles(nil)[file]
		if !strings.Contains(f, old) {
			t.Fatalf("%s has no %q", file, old)
		}
		return slotFiles(map[string]string{file: strings.Replace(f, old, new, 1)})
	}
	mode := func(m string) string { return `{"file":"subject.path","mode":"` + m + `"}` }
	two := in("ui/base-editor.json", `{"file":"subject.path"}`, mode("keep"))
	two["ui/base-menu.json"] = strings.Replace(two["ui/base-menu.json"], `{"file":"subject.path"}`, mode("keep"), 1)
	two["ui/base-drop.json"] = strings.Replace(two["ui/base-drop.json"], `{"file":"drop.value"}`, `{"file":"drop.value","mode":"delete"}`, 1)
	for _, c := range []struct {
		name string
		edit map[string]string
		want string
	}{
		{"a drop with another literal than the menu", two, "with the same holes"},
		{"a menu entry on one fixed file", in("ui/base-menu.json", "subject.path", "README.md"), `accepts "*.csv", which no explorer-item or editor-action entry`},
		{"one id, confirm in one place", in("ui/base-editor.json", `"kind":"plain"`, `"kind":"plain","confirm":true`), `the host act "base-on" is declared differently`},
		{"a file or a link has no subject", in("ui/base-drop.json", `"accepts":["file"],"act":{"intent":"host","id":"base-on","kind":"plain","holes":{"file":"drop.value"}}`,
			`"accepts":["file","link"],"act":{"intent":"host","id":"base-on","kind":"plain","holes":{"file":"subject.path"}}`), `"subject.path" is not a value here`},
		{"a setup step has no identity", in("ui/setup.json", `"confirm":true`, `"holes":{"me":"identity.name"}`), `"identity.name" is not a value here`},
		{"a panel-view input a file does not have", slotFiles(map[string]string{"queries/pv.rq": "SELECT ?s WHERE { ?s ?p $f }\n",
			"ui/story.json": `{"slot":"panel-view","label":"S","when":{"kind":"file"},"viewer":"preview","query":"pv","inputs":{"f":"subject.claim"}}`}), "which a file does not have"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if _, err := buildUI(t, c.edit); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("want a refusal with %q, got %v", c.want, err)
			}
		})
	}
	// The editor's entry alone is enough for a drop, and * and ** are every file.
	for _, every := range []string{"*", "**"} {
		only := slotFiles(map[string]string{"ui/base-editor.json": `{"slot":"editor-action","label":"B","when":{"kind":"file","paths":["` + every + `"]},"act":` + baseOnAct + `}`})
		delete(only, "ui/base-menu.json")
		if _, err := buildUI(t, only); err != nil {
			t.Errorf("%s must build: %v", every, err)
		}
	}
}
