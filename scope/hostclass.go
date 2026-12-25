package scope

// Where a capability or a slot works (kton-cockpit ADR-041 section 2). The class stands beside the name, here
// and nowhere else, so every host reads the same list: Go through CapabilityClass and SlotClass, any
// other host through `scope classes`, which prints Classes as JSON.
//
// Web-safe means a kton-web page can offer it: it reads signed records and package bytes, or moves
// to another view. It does not say that what it reads is public. Host-only needs a key, a cockpit, a
// process or a sign-in on this machine. What a host does with a block or an entry it cannot serve is
// the host's; ktonpkg refuses nothing by class.
const (
	ClassWebSafe  = "web-safe"
	ClassHostOnly = "host-only"
)

// Capability is a capability a block may name.
type Capability struct {
	Name string `json:"name"`
	// Act says that it signs, writes or runs. An act never hides a block, so it is only optional.
	Act   bool   `json:"act"`
	Class string `json:"class"`
}

// Slot is a place a host shows an entry at. It has a class of its own, because an entry without a
// block names no capability.
type Slot struct {
	Name  string `json:"name"`
	Class string `json:"class"`
}

// HostClasses is the whole list, as `scope classes` prints it.
type HostClasses struct {
	Capabilities []Capability `json:"capabilities"`
	Slots        []Slot       `json:"slots"`
}

var capabilities = []Capability{
	{Name: "query@1", Class: ClassWebSafe},
	{Name: "product@1", Class: ClassWebSafe},
	{Name: "graph@1", Class: ClassWebSafe},
	{Name: "content@1", Class: ClassWebSafe},
	{Name: "open@1", Class: ClassWebSafe},
	{Name: "host@1", Class: ClassHostOnly},
	// identity@1 answers who is signed in, where, and whether the sign-in still works: the account at
	// a server, not the signing key. It is data, so a block may require it; signing in and out are
	// acts of the module that declares the sign-in (ADR-041 section 5).
	{Name: "identity@1", Class: ClassHostOnly},
	{Name: "run@1", Act: true, Class: ClassHostOnly},
	{Name: "record@1", Act: true, Class: ClassHostOnly},
	{Name: "sign@1", Act: true, Class: ClassHostOnly},
	// No host provides communication@1 yet; host-only until its owner says otherwise.
	{Name: "communication@1", Act: true, Class: ClassHostOnly},
}

var slots = []Slot{
	{Name: "activity", Class: ClassWebSafe},
	{Name: "home-tile", Class: ClassWebSafe},
	{Name: "status-item", Class: ClassWebSafe},
	{Name: "review-view", Class: ClassWebSafe},
	{Name: "record-view", Class: ClassWebSafe},
	{Name: "run-action", Class: ClassHostOnly},
	{Name: "finding-source", Class: ClassWebSafe},
	{Name: "material-editor", Class: ClassWebSafe},
	{Name: "claim-check", Class: ClassWebSafe},
	// The five of ADR-041 section 6 (fileslots.go).
	{Name: SlotExplorerItem, Class: ClassHostOnly},
	{Name: SlotEditorAction, Class: ClassHostOnly},
	{Name: SlotPanelView, Class: ClassHostOnly},
	{Name: SlotSetupStep, Class: ClassHostOnly},
	{Name: SlotDropTarget, Class: ClassHostOnly},
}

// Classes is a copy of the list of capabilities and slots with their classes.
func Classes() HostClasses {
	return HostClasses{
		Capabilities: append([]Capability(nil), capabilities...),
		Slots:        append([]Slot(nil), slots...),
	}
}

// CapabilityClass is a capability's class. One that is not declared counts as host-only.
func CapabilityClass(name string) string {
	for _, c := range capabilities {
		if c.Name == name && c.Class != "" {
			return c.Class
		}
	}
	return ClassHostOnly
}

// SlotClass is a slot's class. One that is not declared counts as host-only.
func SlotClass(name string) string {
	for _, s := range slots {
		if s.Name == name && s.Class != "" {
			return s.Class
		}
	}
	return ClassHostOnly
}

func capabilityNames(act bool) []string {
	var out []string
	for _, c := range capabilities {
		if c.Act == act {
			out = append(out, c.Name)
		}
	}
	return out
}

func slotNames() []string {
	var out []string
	for _, s := range slots {
		out = append(out, s.Name)
	}
	return out
}
