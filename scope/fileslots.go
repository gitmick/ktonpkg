package scope

import (
	"fmt"
	"reflect"
	"strings"
)

// The five slots of kton-cockpit ADR-041 section 6: four about a file in the checkout, and the steps
// of first-run setup.
//
//	explorer-item  marks on files, or an act on the selected file
//	               {"slot":"explorer-item","label":…,"when":{"kind":"file"},"query":…}   or "source":{"host":…}
//	               {"slot":"explorer-item","label":…,"when":{"kind":"file","paths":["*.R"]},"act":{…}}
//	editor-action  an act on the open file: when and act
//	panel-view     a view with a file as its subject: when, and a viewer or a composition
//	setup-step     a check and its fix: source and act
//	drop-target    what may be dropped, and the act it starts: accepts and act, and when for its files
//
// An act here is a host act (host.go): the package names it by id and carries no command, and the
// window maps <package>/<id> once. So one act may stand in several entries and cannot do different
// things there. The entry's label is what the act is called, so the act has none of its own.
const (
	SlotExplorerItem = "explorer-item"
	SlotEditorAction = "editor-action"
	SlotPanelView    = "panel-view"
	SlotSetupStep    = "setup-step"
	SlotDropTarget   = "drop-target"
)

// fileSlots are the slots whose when is about a file.
var fileSlots = []string{SlotExplorerItem, SlotEditorAction, SlotPanelView, SlotDropTarget}

// MarksShape is what an explorer-item's list gives at least, as projected variables of its query or
// columns of its host source: one row per marked file, ?path its path in the checkout and ?badge a
// mark of at most MaxBadge characters. It may also give MarksOptional: ?colour one of MarkColours,
// and ?tooltip a text. One list answers for all files, so its query is not bound to a file.
//
// The values are known only when the list is read, so the build does not check them and the host does
// (ui-shell, 25.12.): a longer badge goes into the tooltip and not into the mark; an unknown
// colour is shown as none; a row is not shown when its path is absolute, has a .. or is outside
// the entry's when (MatchesPath).
var (
	MarksShape    = []string{"path", "badge"}
	MarksOptional = []string{"colour", "tooltip"}
)

// MaxBadge is how many characters of a badge a host shows; an editor's file mark has room for two.
const MaxBadge = 2

// MarkColours are the values of a mark's colour, by meaning: the host picks the theme's colour for each.
var MarkColours = []string{"ok", "attention", "problem", "muted"}

// SetupCheckShape is the column a setup-step's check gives at least: one row per problem, as a
// claim-check does. No row means that the step is done. It may also give a column detail. The fix is
// for the step as a whole and gets no value of a row, so a check whose problems need different fixes
// is several steps.
var SetupCheckShape = []string{"problem"}

// What a drop-target accepts: a file of the checkout, a file from outside it, or a link.
const (
	DropFile    = "file"
	DropOutside = "outside-file"
	DropLink    = "link"
)

// DropKinds are the values of accepts.
var DropKinds = []string{DropFile, DropOutside, DropLink}

// DropValue is the hole source of what was dropped: a file's path in the checkout, the path of a file
// from outside, or the link's address. The same value fills it when the act is started without a
// drop and the shell asks for the path or the address.
//
// What the host keeps to (ui-shell, 25.12.): a link is an http or https address and an outside file
// an absolute path, nothing else. No value may reach the command as an option: where an act's hole
// takes a path in the checkout that begins with -, from drop.value or subject.path, the host passes it as
// ./-…. A view or a query gets the plain path, because records hold it that way. Several files
// dropped at once are listed and asked for once, and the act runs once per file, one after the other.
//
// The command cannot tell from the value which kind it got. Where that matters, write one entry per
// kind, with the same act and a literal hole:
//
//	{"slot":"drop-target", …, "accepts":["link"], "act":{…,"id":"take-in","holes":{"from":"drop.value","kind":"link"}}}
//	{"slot":"drop-target", …, "accepts":["outside-file"], "act":{…,"id":"take-in","holes":{"from":"drop.value","kind":"file"}}}
const DropValue = "drop.value"

// fileValues are the hole sources of an act on a file, besides a literal.
var fileValues = []string{"subject.path", "subject.id", "subject.iri", "identity.name"}

// notOfAFile are the shell values a file never has.
var notOfAFile = []string{"subject.claim", "subject.type", "subject.scope"}

// fileSlotProblems checks what source, act and accepts mean in an entry, and that no other slot has
// them.
func (p *uiPackage) fileSlotProblems(e UIEntry) []string {
	var out []string
	add := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	// refuse names the fields this slot does not take.
	refuse := func(fields ...string) {
		set := map[string]bool{"query": e.Query != "", "ray": e.Ray != "", "viewer": e.Viewer != "", "control": e.Control != "",
			"composition": e.Composition != "", "source": e.Source != nil, "act": e.Act != nil, "accepts": e.Accepts != nil, "when": e.When != nil}
		for _, f := range fields {
			if set[f] {
				add("slot %s takes no %s", e.Slot, f)
			}
		}
	}
	aboutFile := func() {
		if e.When == nil || e.When.Kind != KindFile {
			add("slot %s needs when with kind file", e.Slot)
		}
	}
	switch e.Slot {
	case SlotExplorerItem:
		aboutFile()
		refuse("ray", "viewer", "control", "composition", "accepts")
		n := 0
		for _, is := range []bool{e.Query != "", e.Source != nil, e.Act != nil} {
			if is {
				n++
			}
		}
		if n != 1 {
			add("slot explorer-item needs one of query, source (its marks) or act")
		}
		if q, ok := p.queries[e.Query]; ok {
			if miss := missingProjection(q, MarksShape); len(miss) > 0 {
				add("the query %q does not project ?%s", e.Query, strings.Join(miss, ", ?"))
			}
		}
		for _, k := range sortedKeys(e.Inputs) {
			if strings.HasPrefix(e.Inputs[k], "subject.") {
				add("input %s binds %s: one list marks all files, so it is not asked per file", k, e.Inputs[k])
			}
		}
		out = append(out, p.entrySourceProblems(e.Source, MarksShape)...)
		out = append(out, entryActProblems(e.Act, fileValues)...)
	case SlotEditorAction:
		aboutFile()
		refuse("query", "ray", "viewer", "control", "composition", "source", "accepts")
		if e.Act == nil {
			add("slot editor-action needs an act")
		}
		out = append(out, entryActProblems(e.Act, fileValues)...)
	case SlotPanelView:
		aboutFile()
		refuse("ray", "control", "source", "act", "accepts")
		if e.Viewer == "" && e.Composition == "" {
			add("slot panel-view needs a viewer or composition")
		}
		for _, k := range sortedKeys(e.Inputs) {
			if v := e.Inputs[k]; has(notOfAFile, v) {
				add("input %s binds %s, which a file does not have", k, v)
			}
		}
		if c, ok := p.compositions[e.Composition]; ok && c.Subject != nil && c.Subject.Kind != KindFile {
			add("slot panel-view shows a file; the composition %q is about a %s", e.Composition, c.Subject.Kind)
		}
	case SlotSetupStep:
		refuse("query", "ray", "viewer", "control", "composition", "accepts", "when")
		if e.Source == nil || e.Act == nil {
			add("slot setup-step needs a source (its check) and an act (its fix)")
		}
		out = append(out, p.entrySourceProblems(e.Source, SetupCheckShape)...)
		out = append(out, entryActProblems(e.Act, nil)...)
	case SlotDropTarget:
		refuse("query", "ray", "viewer", "control", "composition", "source")
		if e.Act == nil {
			add("slot drop-target needs an act")
		}
		if len(e.Accepts) == 0 {
			add("slot drop-target accepts nothing; it names one or more of %s", strings.Join(DropKinds, ", "))
		}
		seen := map[string]bool{}
		for _, k := range e.Accepts {
			if !has(DropKinds, k) {
				add("accepts %q, which is not one of %s", k, strings.Join(DropKinds, ", "))
			}
			if seen[k] {
				add("accepts %s twice", k)
			}
			seen[k] = true
		}
		if e.When != nil && (e.When.Kind != KindFile || !seen[DropFile]) {
			add("a drop-target's when narrows the files of the checkout it accepts: kind file, with file in accepts")
		}
		// Only a file of the checkout is a subject. What comes from outside has a value and nothing else.
		values := []string{DropValue, "identity.name"}
		if len(e.Accepts) == 1 && seen[DropFile] {
			values = append([]string{DropValue}, fileValues...)
		}
		out = append(out, entryActProblems(e.Act, values)...)
	default:
		if has(Slots, e.Slot) {
			refuse("source", "act", "accepts")
		}
	}
	return out
}

// entrySourceProblems checks an entry's host source: a rows source of the package with the columns.
func (p *uiPackage) entrySourceProblems(s *UseSource, shape []string) []string {
	if s == nil {
		return nil
	}
	h, ok := p.hostSources[s.Host]
	if !ok {
		return []string{fmt.Sprintf("the host source %q is not in the package (ui/host/<id>.json)", s.Host)}
	}
	if h.Format != "rows" {
		return []string{fmt.Sprintf("the host source %q is not a rows source", s.Host)}
	}
	var out []string
	for _, c := range shape {
		if !has(h.Columns, c) {
			out = append(out, fmt.Sprintf("the host source %q has no column %s", s.Host, c))
		}
	}
	return out
}

// entryActProblems checks an entry's act: a host act with an id and a kind, whose holes are literals or
// one of values.
func entryActProblems(a *Act, values []string) []string {
	if a == nil {
		return nil
	}
	var out []string
	add := func(format string, args ...any) { out = append(out, "act: "+fmt.Sprintf(format, args...)) }
	if a.Intent != "host" {
		add("intent %q is not host: an entry's act is mapped by the window", a.Intent)
	}
	if a.Control != "" || a.Ray != "" || a.From != nil || len(a.Fields) > 0 {
		add("a host act names no control, ray, from or fields: the window maps what it runs")
	}
	if a.When != nil {
		add("when picks rows, and an entry has none")
	}
	if a.Label != "" {
		add("has a label; the entry's label is what it is called")
	}
	if a.ID == "" {
		add("needs an id")
	} else if strings.ContainsAny(a.ID, "/ ") {
		add("the id %q has a / or a space: the window maps <package>/<id>", a.ID)
	}
	if !has(HostActKinds, a.Kind) {
		add("kind %q is not one of %s", a.Kind, strings.Join(HostActKinds, ", "))
	}
	for _, k := range sortedKeys(a.Holes) {
		v := a.Holes[k]
		if has(values, v) {
			continue
		}
		// A source this place does not have would otherwise pass as a literal and reach the command.
		for _, pre := range []string{"subject.", "drop.", "identity.", "row.", "var.", "part.", "composition."} {
			if strings.HasPrefix(v, pre) {
				may := "a literal"
				if len(values) > 0 {
					may = strings.Join(values, ", ") + " or a literal"
				}
				add("hole %s: %q is not a value here (%s)", k, v, may)
				break
			}
		}
	}
	return out
}

// dropProblems refuses a drop that is the only way to an act (ADR-041 section 6): for the files of the
// checkout a drop-target takes, an explorer-item or editor-action entry names the same act with the
// same holes, since another literal is another thing to do. That entry has to apply to the same files:
// to every file, or among its paths is each of the drop's. For a link or a
// file from outside the shell offers the act itself and asks for the address or the path.
func dropProblems(ui map[string]UIEntry) []string {
	var out []string
	for _, n := range sortedKeys(ui) {
		d := ui[n]
		if d.Slot != SlotDropTarget || d.Act == nil || !has(d.Accepts, DropFile) {
			continue
		}
		found, all := false, false
		paths := map[string]bool{}
		for _, m := range sortedKeys(ui) {
			e := ui[m]
			if (e.Slot != SlotExplorerItem && e.Slot != SlotEditorAction) || e.Act == nil || e.Act.ID != d.Act.ID || e.When == nil || !sameHoles(*e.Act, *d.Act) {
				continue
			}
			found = true
			all = all || len(e.When.Paths) == 0 || has(e.When.Paths, "*") || has(e.When.Paths, "**")
			for _, pat := range e.When.Paths {
				paths[pat] = true
			}
		}
		if !found {
			out = append(out, fmt.Sprintf("ui %q: a drop is never the only way: no explorer-item or editor-action entry names the act %q with the same holes", n, d.Act.ID))
			continue
		}
		if all {
			continue
		}
		if d.When == nil || len(d.When.Paths) == 0 {
			out = append(out, fmt.Sprintf("ui %q: accepts every file, but the explorer-item and editor-action entries of the act %q apply only to some", n, d.Act.ID))
			continue
		}
		for _, pat := range d.When.Paths {
			if !paths[pat] {
				out = append(out, fmt.Sprintf("ui %q: accepts %q, which no explorer-item or editor-action entry of the act %q applies to", n, pat, d.Act.ID))
			}
		}
	}
	return out
}

// sameHoles says that two acts fill their holes alike: the same literals and the same values, where a
// dropped file's drop.value is its subject.path.
func sameHoles(a, b Act) bool {
	gets := func(v string) string {
		if v == DropValue {
			return "subject.path"
		}
		return v
	}
	for k, v := range a.Holes {
		if w, ok := b.Holes[k]; !ok || gets(v) != gets(w) {
			return false
		}
	}
	return len(a.Holes) == len(b.Holes)
}

// sameActProblems says where one act id stands for two acts. Entries and the uses of a composition fill
// the holes from different places, and each has its own label; what the window maps, the kind, confirm and
// the names of the holes, is the same everywhere.
func (p *uiPackage) sameActProblems(ui map[string]UIEntry) []string {
	type mapped struct {
		Kind    string
		Confirm bool
		Holes   []string
	}
	of := func(a Act) mapped { return mapped{a.Kind, a.Confirm, sortedKeys(a.Holes)} }
	seen := map[string]mapped{}
	for id, a := range p.hostActs {
		seen[id] = of(a)
	}
	var out []string
	for _, n := range sortedKeys(ui) {
		a := ui[n].Act
		if a == nil || a.ID == "" {
			continue
		}
		if prev, ok := seen[a.ID]; ok && !reflect.DeepEqual(prev, of(*a)) {
			out = append(out, fmt.Sprintf("ui %q: the host act %q is declared differently elsewhere in the package (kind, confirm or its holes)", n, a.ID))
			continue
		}
		seen[a.ID] = of(*a)
	}
	return out
}
