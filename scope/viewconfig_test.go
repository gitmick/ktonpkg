package scope

import (
	"strings"
	"testing"
)

const pmxView = `{"view":"kton-web/view@1","name":"pmx","label":"PMX",
	"groups":[{"id":"model","label":"Model","axis":"l"}],"_note":"content is kton-web's to check",
	"viewers":{"graph":{"profiles":{}}}}
`

func TestViewConfig_TravelsAsAMember(t *testing.T) {
	r, err := buildUI(t, map[string]string{"views/pmx.json": pmxView})
	if err != nil {
		t.Fatal(err)
	}
	vs, err := r.ViewConfigs()
	if err != nil || len(vs) != 1 || string(vs["pmx"]) != pmxView {
		t.Fatalf("view configs: %q %v", vs, err)
	}
	ms, err := r.Members()
	if err != nil {
		t.Fatal(err)
	}
	var hash string
	for _, m := range ms {
		if m.Role == RoleViewConfig && m.Name == "pmx" {
			hash = m.Hash
		}
	}
	if hash == "" {
		t.Fatalf("no member of role view: %+v", ms)
	}
	if b, err := r.MemberBytes(hash); err != nil || string(b) != pmxView {
		t.Fatalf("member bytes: %q %v", b, err)
	}
	if bs, _ := r.Blocks(); len(bs) != 2 {
		t.Fatalf("the views folder is not the viewers folder: blocks %d", len(bs))
	}
	if vw, _ := r.Viewers(); hasKey(vw, "pmx") {
		t.Fatalf("a view configuration became a viewer: %v", vw)
	}
}

func TestViewConfig_Refusals(t *testing.T) {
	for _, c := range []struct{ name, body, want string }{
		{"not JSON", `{"view":`, "is not a JSON object"},
		{"an array", `[{"view":"kton-web/view@1","name":"pmx"}]`, "is not a JSON object"},
		{"null", `null`, "is not a JSON object"},
		{"no marker", `{"name":"pmx"}`, `says no "view"; one of kton-web/view@1`},
		{"unknown format", `{"view":"kton-web/view@2","name":"pmx"}`, `"view" "kton-web/view@2" is not one of kton-web/view@1`},
		{"marker not a string", `{"view":1,"name":"pmx"}`, `"view" 1 is not one of`},
		{"no name", `{"view":"kton-web/view@1"}`, `says no "name"; it is the file's`},
		{"name not the file's", `{"view":"kton-web/view@1","name":"qm"}`, `says it is "qm", not the file's "pmx"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := buildUI(t, map[string]string{"views/pmx.json": c.body})
			if err == nil || !strings.Contains(err.Error(), `view "pmx": `+c.want) {
				t.Fatalf("want %q, got %v", c.want, err)
			}
		})
	}
}

func hasKey[T any](m map[string]T, k string) bool {
	_, ok := m[k]
	return ok
}

// A revision written past AddViewConfig (another writer, an older ktonpkg) is checked again on read.
func TestViewConfig_ReadChecksAgain(t *testing.T) {
	r, err := buildUI(t, map[string]string{"views/pmx.json": pmxView})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.addNamed(RoleViewConfig, "qm", []byte(`{"view":"kton-web/view@9","name":"qm"}`)); err != nil {
		t.Fatal(err)
	}
	if vs, err := r.ViewConfigs(); err == nil || !strings.Contains(err.Error(), `view "qm"`) {
		t.Fatalf("an unknown format was read without a word: %q %v", vs, err)
	}
}
