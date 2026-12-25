package scope

import (
	"reflect"
	"strings"
	"testing"
)

// The table of ADR-041 section 2, written out: a class that changes here changes what a page shows.
func TestClasses_AreTheADRsTable(t *testing.T) {
	wantCaps := map[string]string{
		"query@1": "web-safe", "content@1": "web-safe", "product@1": "web-safe", "graph@1": "web-safe", "open@1": "web-safe",
		"sign@1": "host-only", "record@1": "host-only", "run@1": "host-only", "host@1": "host-only", "identity@1": "host-only",
		"communication@1": "host-only",
	}
	wantSlots := map[string]string{
		"activity": "web-safe", "home-tile": "web-safe", "status-item": "web-safe", "review-view": "web-safe",
		"record-view": "web-safe", "claim-check": "web-safe", "finding-source": "web-safe", "material-editor": "web-safe",
		"run-action": "host-only", "explorer-item": "host-only", "editor-action": "host-only", "panel-view": "host-only",
		"setup-step": "host-only", "drop-target": "host-only",
	}
	gotCaps, gotSlots := map[string]string{}, map[string]string{}
	c := Classes()
	for _, x := range c.Capabilities {
		gotCaps[x.Name] = x.Class
		if CapabilityClass(x.Name) != x.Class {
			t.Errorf("CapabilityClass(%s) = %s, the list says %s", x.Name, CapabilityClass(x.Name), x.Class)
		}
	}
	for _, x := range c.Slots {
		gotSlots[x.Name] = x.Class
		if SlotClass(x.Name) != x.Class {
			t.Errorf("SlotClass(%s) = %s, the list says %s", x.Name, SlotClass(x.Name), x.Class)
		}
	}
	if !reflect.DeepEqual(gotCaps, wantCaps) {
		t.Errorf("capabilities: %v, want %v", gotCaps, wantCaps)
	}
	if !reflect.DeepEqual(gotSlots, wantSlots) {
		t.Errorf("slots: %v, want %v", gotSlots, wantSlots)
	}
}

func TestClasses_WhatIsNotDeclaredIsHostOnly(t *testing.T) {
	if CapabilityClass("network@1") != ClassHostOnly || SlotClass("sidebar") != ClassHostOnly {
		t.Fatal("an unknown capability or slot must count as host-only")
	}
}

// The names used before keep their order and their side of the data/act line.
func TestClasses_NamesInUseStay(t *testing.T) {
	if got := strings.Join(DataCapabilities, " "); got != "query@1 product@1 graph@1 content@1 open@1 host@1 identity@1" {
		t.Errorf("data capabilities: %s", got)
	}
	if got := strings.Join(ActCapabilities, " "); got != "run@1 record@1 sign@1 communication@1" {
		t.Errorf("act capabilities: %s", got)
	}
	if got := strings.Join(Slots, " "); got != "activity home-tile status-item review-view record-view run-action finding-source material-editor claim-check explorer-item editor-action panel-view setup-step drop-target" {
		t.Errorf("slots: %s", got)
	}
}

func TestClasses_ACallerCannotChangeTheList(t *testing.T) {
	Classes().Capabilities[0].Class = ClassHostOnly
	Classes().Slots[0].Class = ClassHostOnly
	if CapabilityClass("query@1") != ClassWebSafe || SlotClass("activity") != ClassWebSafe {
		t.Fatal("Classes must return a copy")
	}
}

// identity@1 is data: a block may require it.
func TestBlock_MayRequireIdentity(t *testing.T) {
	for _, field := range []string{"requires", "optional"} {
		if _, err := buildUI(t, map[string]string{"ui/blocks/text.json": `{"viewer":"preview","` + field + `":["identity@1"]}`}); err != nil {
			t.Errorf("%s identity@1: %v", field, err)
		}
	}
}
