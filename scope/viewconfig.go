package scope

import (
	"encoding/json"
	"fmt"
	"strings"
)

// A view configuration is a viewer's vocabulary: term labels and groups, questions, perspectives,
// layouts and per-viewer sections (kton-web ADR-001 E (c), MH 15.12.2026; kton-web docs/VIEW-CONFIG.md).
// A package carries it as views/<name>.json, and a host that installs the package hands it to its
// viewers. Do not confuse it with viewers/<name>.json, which declares a viewer (Viewer).
//
// ktonpkg checks the structure only: a JSON object whose "view" names a known format and whose
// "name" is the file's. The content is the format's to check (kton-web's validate); the bytes pass
// through unchanged. The name only has to be a member name here, which allows more than kton-web's
// [a-z][a-z0-9-]*: a host runs kton-web's check when it installs the package.

// RoleViewConfig is a view configuration: views/<name>.json.
const RoleViewConfig = "view"

// ViewConfigFormats are the view configuration formats a package may carry. A closed set, so a new format
// is a ktonpkg release, as a new tree count is.
var ViewConfigFormats = []string{"kton-web/view@1"}

// AddViewConfig lays a view configuration down (views/<name>.json).
func (r *Revision) AddViewConfig(name string, body []byte) (string, error) {
	if msg := viewConfigProblem(name, body); msg != "" {
		return "", fmt.Errorf("view %q: %s", name, msg)
	}
	return r.addNamed(RoleViewConfig, name, body)
}

// ViewConfigs are the revision's view configurations by name, as their bytes, each checked as AddViewConfig checks it.
func (r *Revision) ViewConfigs() (map[string][]byte, error) {
	vs, err := r.named(RoleViewConfig)
	if err != nil {
		return nil, err
	}
	for _, n := range sortedKeys(vs) {
		if msg := viewConfigProblem(n, vs[n]); msg != "" {
			return nil, fmt.Errorf("revision %s: view %q: %s", r.Label, n, msg)
		}
	}
	return vs, nil
}

func viewConfigProblem(name string, body []byte) string {
	var v map[string]json.RawMessage
	if err := json.Unmarshal(body, &v); err != nil || v == nil {
		return "is not a JSON object"
	}
	var format string
	if raw, ok := v["view"]; !ok {
		return fmt.Sprintf(`says no "view"; one of %s`, strings.Join(ViewConfigFormats, ", "))
	} else if json.Unmarshal(raw, &format) != nil || !has(ViewConfigFormats, format) {
		return fmt.Sprintf(`"view" %s is not one of %s`, raw, strings.Join(ViewConfigFormats, ", "))
	}
	var n string
	if raw, ok := v["name"]; !ok {
		return `says no "name"; it is the file's`
	} else if json.Unmarshal(raw, &n) != nil || n != name {
		return fmt.Sprintf(`says it is %s, not the file's %q`, raw, name)
	}
	return ""
}
