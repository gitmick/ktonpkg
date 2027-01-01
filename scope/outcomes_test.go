package scope

import (
	"strings"
	"testing"
)

const outcomeInput = `{"type":"object","properties":{"outcome":{"oneOf":[` +
	`{"const":"accepted","title":"Accept"},{"const":"rejected","title":"Reject"},{"const":"other","title":"My own answer"}]}}}`

func outcomeControl(kind, outcomes, input string) map[string]string {
	return map[string]string{"controls/attend.json": `{"kind":"` + kind + `","say":{"template":"reads"},"input":` + input + `,"outcomes":` + outcomes + `}`}
}

// A decide control says which of its outcomes turns the matter down and which is an answer of one's own.
func TestControl_OutcomesReadBack(t *testing.T) {
	r, err := buildUI(t, outcomeControl("decision", `{"reject":"rejected","own-answer":"other"}`, outcomeInput))
	if err != nil {
		t.Fatal(err)
	}
	cs, err := r.Controls()
	if err != nil {
		t.Fatal(err)
	}
	got := cs["attend"].Outcomes
	if len(got) != 2 || got[OutcomeReject] != "rejected" || got[OutcomeOwnAnswer] != "other" {
		t.Fatalf("outcomes read back: %v", got)
	}
	if cs["confirm"].Outcomes != nil {
		t.Fatalf("a control without outcomes reads back with %v", cs["confirm"].Outcomes)
	}
	if _, err := buildUI(t, outcomeControl("decision", `{"reject":"rejected"}`, outcomeInput)); err != nil {
		t.Errorf("one outcome alone: %v", err)
	}
}

func TestControl_OutcomesRefused(t *testing.T) {
	for _, c := range []struct{ name, kind, outcomes, input, want string }{
		{"unknown key", "decision", `{"accept":"accepted"}`, outcomeInput, `"accept" is not one of reject, own-answer`},
		{"value not offered", "decision", `{"reject":"declined"}`, outcomeInput, `reject is "declined", which input.properties.outcome does not offer (accepted, rejected, other)`},
		{"the title instead of the const", "decision", `{"reject":"Reject"}`, outcomeInput, `does not offer`},
		{"both on one value", "decision", `{"reject":"other","own-answer":"other"}`, outcomeInput, `own-answer and reject are both "other"`},
		{"on a record", "record", `{"reject":"rejected"}`, outcomeInput, "outcomes belong to a decision, not to a record"},
		{"no outcome input", "decision", `{"reject":"rejected"}`, `{"type":"object"}`, "input.properties.outcome has no oneOf with a const"},
		{"an enum, not oneOf", "decision", `{"reject":"rejected"}`, `{"type":"object","properties":{"outcome":{"enum":["rejected"]}}}`, "has no oneOf with a const"},
		{"empty", "decision", `{}`, outcomeInput, "outcomes is empty"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := buildUI(t, outcomeControl(c.kind, c.outcomes, c.input))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want a refusal with %q, got %v", c.want, err)
			}
		})
	}
}
