package scope

import (
	"encoding/json"
	"strings"
	"testing"
)

// hostFiles are the workbench MVP's shapes (ui-shell FORMATS-host.md): a rows and a text host source,
// a block that reads host sources, and a side-bar view over the sessions with two host acts.
func hostFiles(edit map[string]string) map[string]string {
	files := map[string]string{
		"ui/host/sessions.json": `{"id":"sessions","format":"rows","columns":["name","state","host","pending","dir","owner","surface","waitingFor"],
			"read":["open","focus","afterAct","refresh",{"interval":30}]}`,
		"ui/host/status.json":   `{"format":"text","read":["open","refresh"]}`,
		"ui/blocks/rows.json":   `{"viewer":"preview","requires":["host@1"]}`,
		"ui/blocks/status.json": `{"viewer":"preview","optional":["host@1"]}`,
		"ui/compositions/sessions.json": `{"kind":"view",
			"options":{"place":"sidebar","tree":{"key":"name","label":"name","description":["state","host","pending"],"tooltip":["dir","owner"],"parent":"surface","bySurface":"name","count":"waiting",
			  "badge":{"count":"rows","where":{"column":"waitingFor","in":["$me"]}}}},
			"parts":[{"id":"list","blocks":[{"id":"sessions","use":"rows","source":{"host":"sessions"},
			  "acts":[{"intent":"host","id":"attach","label":"Attach","kind":"terminal","holes":{"name":"row.name"},
			           "when":{"column":"state","in":["idle","busy","held"]}},
			          {"intent":"host","id":"stop","label":"Stop","kind":"plain","confirm":true,"holes":{"name":"row.name","how":"now"},
			           "when":{"column":"state","in":["idle","busy","attached","held"]}}]}]}]}`,
		"ui/compositions/status.json": `{"kind":"view","parts":[{"id":"status","blocks":[{"use":"status","source":{"host":"status"}}]}]}`,
	}
	for k, v := range edit {
		files[k] = v
	}
	return files
}

func TestHost_TheMVPShapesBuildAndCompose(t *testing.T) {
	r, err := buildUI(t, hostFiles(nil))
	if err != nil {
		t.Fatal(err)
	}
	hs, err := r.HostSources()
	if err != nil || len(hs) != 2 || hs["sessions"].Format != "rows" {
		t.Fatalf("host sources: %v %v", hs, err)
	}
	c, needs, err := Compose(ComposeRequest{Package: "render", Composition: "sessions", Subject: fixtureSubject,
		Packages: map[string]*Revision{"render": r}})
	if err != nil || len(needs) > 0 {
		t.Fatalf("compose: %v %v", err, needs)
	}
	o := c.Root.Options
	if o == nil || o.Place != "sidebar" || o.Tree == nil || o.Tree.Label != "name" || o.Tree.Badge.Where.In[0] != "$me" ||
		o.Tree.Key != "name" || o.Tree.BySurface != "name" || o.Tree.Count != "waiting" || strings.Join(o.Tree.Description, ",") != "state,host,pending" {
		t.Fatalf("the composition's options are not passed through: %+v", o)
	}
	u := useByKey(c, "list#sessions")
	if u == nil || u.Host == nil || u.Host.Package != "render" || u.Host.ID != "sessions" || u.Host.Format != "rows" ||
		len(u.Host.Columns) != 8 || len(u.Host.Read) != 5 || u.Query != nil || !has(u.Requires, "host@1") {
		t.Fatalf("the host source is not passed through: %+v", u)
	}
	if len(u.Acts) != 2 {
		t.Fatalf("acts: %+v", u.Acts)
	}
	a := u.Acts[1]
	if a.Intent != "host" || a.Package != "render" || a.ID != "stop" || a.Kind != "plain" || !a.Confirm ||
		a.Holes["name"] != "row.name" || a.Holes["how"] != "now" || a.When.Column != "state" || a.About != "" {
		t.Fatalf("the host act is not passed through: %+v", a)
	}
	b, _ := json.Marshal(u)
	if strings.Contains(string(b), "argv") || strings.Contains(string(b), "command") {
		t.Fatalf("a composed host use carries a command: %s", b)
	}
}

// A description may be one column; it is passed on as a list of one.
func TestHost_ADescriptionOfOneColumn(t *testing.T) {
	f := hostFiles(nil)
	f["ui/compositions/sessions.json"] = strings.Replace(f["ui/compositions/sessions.json"], `["state","host","pending"]`, `"state"`, 1)
	r, err := buildUI(t, f)
	if err != nil {
		t.Fatal(err)
	}
	c, _, err := Compose(ComposeRequest{Package: "render", Composition: "sessions", Subject: fixtureSubject,
		Packages: map[string]*Revision{"render": r}})
	if err != nil || strings.Join(c.Root.Options.Tree.Description, ",") != "state" {
		t.Fatalf("description: %v %v", c, err)
	}
}

func TestHost_Refusals(t *testing.T) {
	comp := func(old, new string) map[string]string {
		f := hostFiles(nil)["ui/compositions/sessions.json"]
		if !strings.Contains(f, old) {
			t.Fatalf("sessions.json has no %q", old)
		}
		return hostFiles(map[string]string{"ui/compositions/sessions.json": strings.Replace(f, old, new, 1)})
	}
	cases := []struct {
		name string
		edit map[string]string
		want string
	}{
		{"a command in the package", hostFiles(map[string]string{"ui/host/status.json": `{"format":"text","argv":["sh","x"]}`}), `unknown field "argv"`},
		{"rows without columns", hostFiles(map[string]string{"ui/host/status.json": `{"format":"rows"}`}), "a rows source declares its columns"},
		{"text with columns", hostFiles(map[string]string{"ui/host/status.json": `{"format":"text","columns":["a"]}`}), "a text source has no columns"},
		{"unknown format", hostFiles(map[string]string{"ui/host/status.json": `{"format":"html"}`}), `format "html" is not one of rows, text`},
		{"unknown read", hostFiles(map[string]string{"ui/host/status.json": `{"format":"text","read":["always"]}`}), `read[0] "always" is not one of`},
		{"interval below 10 s", hostFiles(map[string]string{"ui/host/status.json": `{"format":"text","read":[{"interval":5}]}`}), "with N >= 10"},
		{"id not the file's", hostFiles(map[string]string{"ui/host/status.json": `{"id":"other","format":"text"}`}), `says it is "other"`},
		{"unknown host source", comp(`"source":{"host":"sessions"}`, `"source":{"host":"nosuch"}`), `the host source "nosuch" is not in the package`},
		{"host source and a query", hostFiles(map[string]string{"ui/compositions/status.json": `{"kind":"view","parts":[{"blocks":[{"use":"status","source":{"host":"status"},"query":"count"}]}]}`}), "a host source or a query"},
		{"block without host@1", hostFiles(map[string]string{"ui/blocks/status.json": `{"viewer":"preview"}`}), "does not name host@1"},
		{"host act without id", comp(`"id":"attach",`, ``), "a host act needs an id"},
		{"host act id with a slash", comp(`"id":"attach"`, `"id":"a/b"`), `the id "a/b" has a / or a space`},
		{"host act without label", comp(`"label":"Attach",`, ``), "a host act needs a label"},
		{"host act kind", comp(`"kind":"terminal"`, `"kind":"shell"`), `kind "shell" is not one of plain, terminal`},
		{"hole column not in the source", comp(`"holes":{"name":"row.name"}`, `"holes":{"name":"row.nosuch"}`), `hole name: "nosuch" is not a column of the host source "sessions"`},
		{"when column not in the source", comp(`"when":{"column":"state","in":["idle","busy","held"]}`, `"when":{"column":"mood","in":["x"]}`), `when: "mood" is not a column`},
		{"when without values", comp(`"in":["idle","busy","held"]`, `"in":[]`), "when lists no values"},
		{"host act naming a control", comp(`"kind":"terminal",`, `"kind":"terminal","control":"confirm",`), "a host act names no control, ray, from or fields"},
		{"one id, two acts", comp(`"id":"stop"`, `"id":"attach"`), `the host act "attach" is declared differently`},
		{"host fields on a sign act", comp(`"intent":"host","id":"attach"`, `"intent":"sign","control":"confirm","id":"attach"`), "id, kind, holes, confirm and when are a host act's"},
		{"a row hole on a use without rows", hostFiles(map[string]string{"ui/compositions/status.json": `{"kind":"view","parts":[{"blocks":[{"use":"status","source":{"host":"status"},
			"acts":[{"intent":"host","id":"x","label":"X","kind":"plain","holes":{"n":"row.name"}}]}]}]}`}), "the use has no rows"},
		{"place not sidebar", comp(`"place":"sidebar"`, `"place":"panel"`), `place "panel" is not one of sidebar`},
		{"place without a tree", comp(`,"tree":{"key":"name","label":"name","description":["state","host","pending"],"tooltip":["dir","owner"],"parent":"surface","bySurface":"name","count":"waiting",
			  "badge":{"count":"rows","where":{"column":"waitingFor","in":["$me"]}}}`, ``), "place sidebar needs a tree"},
		{"tree key not a column", comp(`"key":"name"`, `"key":"id"`), `tree key: "id" is not a column`},
		{"tree bySurface not a column", comp(`"bySurface":"name"`, `"bySurface":"session"`), `tree bySurface: "session" is not a column`},
		{"tree count not known", comp(`"count":"waiting"`, `"count":"open"`), `tree count "open" is not one of waiting`},
		{"tree description column not a column", comp(`["state","host","pending"]`, `["state","where"]`), `tree description: "where" is not a column`},
		{"tree description neither column nor list", comp(`["state","host","pending"]`, `{"a":1}`), "a column or a list of columns"},
		{"tree without a place", comp(`"place":"sidebar",`, ``), "a tree without a place"},
		{"tree column not in the source", comp(`"label":"name"`, `"label":"title"`), `tree label: "title" is not a column`},
		{"tree badge count", comp(`"count":"rows"`, `"count":"items"`), `tree badge counts "items"`},
		{"a placed report", comp(`{"kind":"view"`, `{"kind":"report"`), "place on a report: only a view is placed"},
		{"two sourced uses under a tree", comp(`"parts":[{"id":"list"`, `"parts":[{"id":"more","blocks":[{"use":"status","source":{"host":"status"}}]},{"id":"list"`),
			"a tree shows the rows of one use with a source; the composition has 2"},
		{"a tree over a text source", comp(`"source":{"host":"sessions"},
			  "acts":[{"intent":"host","id":"attach","label":"Attach","kind":"terminal","holes":{"name":"row.name"},
			           "when":{"column":"state","in":["idle","busy","held"]}},
			          {"intent":"host","id":"stop","label":"Stop","kind":"plain","confirm":true,"holes":{"name":"row.name","how":"now"},
			           "when":{"column":"state","in":["idle","busy","attached","held"]}}]`, `"source":{"host":"status"}`), `the host source "status" is not a rows source`},
		{"host emitted as an event", hostFiles(map[string]string{"ui/blocks/status.json": `{"viewer":"preview","optional":["host@1"],"emits":{"host":"iri"}}`}), "emits host, an act"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := buildUI(t, c.edit)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want a refusal with %q, got %v", c.want, err)
			}
		})
	}
}
