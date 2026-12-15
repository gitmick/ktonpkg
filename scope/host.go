package scope

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
)

// The host part of a ui (workbench MVP, MH 03.12.2026; ui-shell FORMATS-host.md): host sources a use
// reads instead of a query, host acts a use offers, and a side-bar tree a composition is placed as.
//
// The package names ids and shapes only. What a source or an act runs is mapped in the window's own,
// local config (.kton/local/host.json), never in the package: a host source or act declares no
// command, and the strict decoding refuses any field it does not know. ktonpkg runs nothing; Compose
// passes host sources and acts through as it passes queries, and the host reads and runs them. A host
// act signs and records nothing.

// RoleHostSource is a host source: ui/host/<id>.json.
const RoleHostSource = "host-source"

// HostFormats are what a host source prints: rows (a JSON array of objects, or {"rows": [...]}) or
// text (stdout as preformatted text).
var HostFormats = []string{"rows", "text"}

// HostReads are when a host source is read again, besides {"interval": N}.
var HostReads = []string{"open", "focus", "afterAct", "refresh"}

// MinHostInterval is the shortest interval a host source may be read at, in seconds.
const MinHostInterval = 10

// HostActKinds: plain runs the mapped line and shows its outcome; terminal opens a terminal on it.
var HostActKinds = []string{"plain", "terminal"}

// HostPlaces are where a composition may be placed besides the host's default.
var HostPlaces = []string{"sidebar"}

// HostSource is one host source. Its id is the file name.
type HostSource struct {
	ID      string            `json:"id,omitempty"` // if given, the file's name
	Format  string            `json:"format"`
	Columns []string          `json:"columns,omitempty"`
	Read    []json.RawMessage `json:"read,omitempty"` // default open, focus, afterAct, refresh
}

// UseSource is what a use reads instead of a query: {"host": <id>}.
type UseSource struct {
	Host string `json:"host"`
}

// HostWhen offers a host act only on rows whose column has one of the values.
type HostWhen struct {
	Column string   `json:"column"`
	In     []string `json:"in"`
}

// CompositionOptions place a composition (only "sidebar" for now) and say how its rows show as a tree.
type CompositionOptions struct {
	Place string `json:"place,omitempty"`
	Tree  *Tree  `json:"tree,omitempty"`
}

// Tree is the side-bar tree of a composition: columns of the rows of its one use with a source.
type Tree struct {
	// Key is the column that names a row: stable ids for expand and selection across reads, and
	// later for a notification once per row (ui-design D1, 04.12.).
	Key   string `json:"key,omitempty"`
	Label string `json:"label"`
	// Description is a column or a list of columns, shown joined with " · ", empty values dropped
	// (ui-design D2: "running · @ai1 · 3 open").
	Description Columns  `json:"description,omitempty"`
	Tooltip     []string `json:"tooltip,omitempty"`
	Parent      string   `json:"parent,omitempty"`
	Badge       *Badge   `json:"badge,omitempty"`
	// BySurface is the column that holds a row's session name; the window's surface switch lists the
	// rows by it (ui-shell, 07.12.).
	BySurface string `json:"bySurface,omitempty"`
	// Count says what the window counts per parent node, in the view's description and in the badge:
	// "waiting", the rows waiting (ui-shell, kton-cockpit #587). A closed set, as place is.
	Count string `json:"count,omitempty"`
}

// TreeCounts are what a tree may count.
var TreeCounts = []string{"waiting"}

// Columns is one column name or a list of them; it is always kept, and passed on, as a list.
type Columns []string

func (c *Columns) UnmarshalJSON(b []byte) error {
	var one string
	if err := json.Unmarshal(b, &one); err == nil {
		*c = Columns{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(b, &many); err != nil {
		return fmt.Errorf("a column or a list of columns: %w", err)
	}
	*c = many
	return nil
}

// Badge counts the rows ("rows"), or those that match where. "$me" in where.in is the window's identity.
type Badge struct {
	Count string    `json:"count"`
	Where *HostWhen `json:"where,omitempty"`
}

// AddHostSource lays a host source down (ui/host/<id>.json), decoded strictly.
func (r *Revision) AddHostSource(name string, body []byte) (string, error) {
	if _, err := decode[HostSource](body); err != nil {
		return "", fmt.Errorf("host source %q: %w", name, err)
	}
	return r.addNamed(RoleHostSource, name, body)
}

// HostSources are the revision's host sources by id.
func (r *Revision) HostSources() (map[string]HostSource, error) {
	return decodeAll[HostSource](r, RoleHostSource)
}

func hostSourceProblems(id string, s HostSource) []string {
	var out []string
	add := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	if s.ID != "" && s.ID != id {
		add("says it is %q", s.ID)
	}
	if strings.ContainsAny(id, "/ ") {
		add("the id %q has a / or a space: the window maps <package>/<id>", id)
	}
	switch s.Format {
	case "rows":
		if len(s.Columns) == 0 {
			add("a rows source declares its columns")
		}
		seen := map[string]bool{}
		for _, c := range s.Columns {
			if c == "" || seen[c] {
				add("column %q is empty or named twice", c)
			}
			seen[c] = true
		}
	case "text":
		if len(s.Columns) > 0 {
			add("a text source has no columns")
		}
	default:
		add("format %q is not one of %s", s.Format, strings.Join(HostFormats, ", "))
	}
	for i, raw := range s.Read {
		var w string
		if json.Unmarshal(raw, &w) == nil {
			if !has(HostReads, w) {
				add("read[%d] %q is not one of %s or {\"interval\": N}", i, w, strings.Join(HostReads, ", "))
			}
			continue
		}
		iv, err := decode[struct {
			Interval int `json:"interval"`
		}](raw)
		if err != nil || iv.Interval < MinHostInterval {
			add("read[%d] is not one of %s or {\"interval\": N} with N >= %d", i, strings.Join(HostReads, ", "), MinHostInterval)
		}
	}
	return out
}

// hostRows says whether a use reads a host source (isHost), whether that source gives rows, and its
// columns. Rows from a query are not checked by column name here.
func (p *uiPackage) hostRows(u Use) (columns []string, isHost, rows bool) {
	if u.Source == nil {
		return nil, false, false
	}
	s, ok := p.hostSources[u.Source.Host]
	if !ok {
		return nil, true, false
	}
	return s.Columns, true, s.Format == "rows"
}

// useSourceProblems checks a use's host source: declared, exclusive with a query, needing host@1.
func (p *uiPackage) useSourceProblems(u Use, block *Block) []string {
	if u.Source == nil {
		return nil
	}
	var out []string
	add := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	if u.Source.Host == "" {
		add("source names no host source")
	} else if _, ok := p.hostSources[u.Source.Host]; !ok {
		add("the host source %q is not in the package (ui/host/%s.json)", u.Source.Host, u.Source.Host)
	}
	if len(u.Query) > 0 || u.Every != nil || u.File != "" {
		add("a use reads a host source or a query, an every or a file, not both")
	}
	if block != nil && !has(block.Requires, "host@1") && !has(block.Optional, "host@1") {
		add("the block does not name host@1, the capability a host source needs")
	}
	return out
}

// hostActProblems checks a host act on a use: its id, kind, holes and when. A row hole and when need
// rows; on a host rows source they must name its columns. seen holds the package's host acts by id: one
// id may be declared on several uses only as the same act, since the window maps <package>/<id> to one
// command.
func (p *uiPackage) hostActProblems(a Act, u Use) []string {
	var out []string
	add := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	if a.Control != "" || a.Ray != "" || a.From != nil || len(a.Fields) > 0 {
		add("a host act names no control, ray, from or fields: the window maps what it runs")
	}
	switch {
	case a.ID == "":
		add("a host act needs an id")
	case strings.ContainsAny(a.ID, "/ "):
		add("the id %q has a / or a space: the window maps <package>/<id>", a.ID)
	default:
		if prev, ok := p.hostActs[a.ID]; ok && !reflect.DeepEqual(prev, a) {
			add("the host act %q is declared differently elsewhere in the package", a.ID)
		}
		p.hostActs[a.ID] = a
	}
	if a.Label == "" {
		add("a host act needs a label")
	}
	if !has(HostActKinds, a.Kind) {
		add("kind %q is not one of %s", a.Kind, strings.Join(HostActKinds, ", "))
	}
	cols, isHost, rows := p.hostRows(u)
	hasRows := rows || len(u.Query) > 0 || u.Every != nil
	column := func(what, c string) {
		switch {
		case c == "":
			add("%s names no column", what)
		case !hasRows:
			add("%s reads the column %q, but the use has no rows", what, c)
		case isHost && rows && !has(cols, c):
			add("%s: %q is not a column of the host source %q", what, c, u.Source.Host)
		}
	}
	for _, k := range sortedKeys(a.Holes) {
		if v := a.Holes[k]; strings.HasPrefix(v, "row.") {
			column("hole "+k, strings.TrimPrefix(v, "row."))
		}
	}
	if a.When != nil {
		column("when", a.When.Column)
		if len(a.When.In) == 0 {
			add("when lists no values")
		}
	}
	return out
}

// compositionOptionsProblems checks a composition's placement: only a view, only the sidebar, with a
// tree over the rows of its one use with a source (a host rows source or a query).
func (p *uiPackage) compositionOptionsProblems(c Composition) []string {
	o := c.Options
	if o == nil {
		return nil
	}
	var out []string
	add := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	if o.Place == "" {
		if o.Tree != nil {
			add("a tree without a place: a tree is how a placed composition shows")
		}
		return out
	}
	if !has(HostPlaces, o.Place) {
		add("place %q is not one of %s", o.Place, strings.Join(HostPlaces, ", "))
	}
	if c.Kind != "view" {
		add("place on a %s: only a view is placed", c.Kind)
	}
	if o.Tree == nil {
		add("place %s needs a tree", o.Place)
		return out
	}
	var sourced []Use
	var walk func(ps []Part)
	walk = func(ps []Part) {
		for _, pt := range ps {
			for _, u := range pt.Blocks {
				if u.Source != nil || len(u.Query) > 0 {
					sourced = append(sourced, u)
				}
			}
			walk(pt.Parts)
		}
	}
	walk(c.Parts)
	if len(sourced) != 1 {
		add("a tree shows the rows of one use with a source; the composition has %d", len(sourced))
		return out
	}
	cols, isHost, rows := p.hostRows(sourced[0])
	if isHost && !rows {
		add("a tree needs rows; the host source %q is not a rows source", sourced[0].Source.Host)
		return out
	}
	t := o.Tree
	column := func(what, col string, required bool) {
		switch {
		case col == "":
			if required {
				add("tree %s names no column", what)
			}
		case isHost && !has(cols, col):
			add("tree %s: %q is not a column of the host source %q", what, col, sourced[0].Source.Host)
		}
	}
	column("key", t.Key, false)
	column("label", t.Label, true)
	for _, c := range t.Description {
		column("description", c, true)
	}
	column("parent", t.Parent, false)
	column("bySurface", t.BySurface, false)
	if t.Count != "" && !has(TreeCounts, t.Count) {
		add("tree count %q is not one of %s", t.Count, strings.Join(TreeCounts, ", "))
	}
	for _, c := range t.Tooltip {
		column("tooltip", c, true)
	}
	if b := t.Badge; b != nil {
		if b.Count != "rows" {
			add("tree badge counts %q; it counts rows", b.Count)
		}
		if b.Where != nil {
			column("badge where", b.Where.Column, true)
			if len(b.Where.In) == 0 {
				add("tree badge where lists no values")
			}
		}
	}
	return out
}
