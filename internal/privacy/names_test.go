package privacy

import (
	"strings"
	"testing"
)

func TestNamesHideAndRestore(t *testing.T) {
	n := NewNames([]string{"Erika Mustermann", "Max von Beispiel", "MAI MUSTER", "Blumen Rosenrot", "Müller, Zoë"})
	for text, want := range map[string]string{
		"Wie viel ging an Erika Mustermann?":     "Wie viel ging an PERSON_1?",
		"wie viel habe ich erika im Mai gegeben": "wie viel habe ich PERSON_1 im Mai gegeben",
		"Erikas Miete und die von Max":           "PERSON_1 Miete und die von PERSON_2",
		"Zoë-Müller, dann Erika, dann ERIKA":     "PERSON_1, dann PERSON_2, dann PERSON_2",
		"Was habe ich bei REWE ausgegeben?":      "Was habe ich bei REWE ausgegeben?",
		"Geld an MUELLER":                        "Geld an PERSON_1",
		"Geld an Mu\u0308ller":                   "Geld an PERSON_1",
		"Was kostet Erikaplatz":                  "Was kostet Erikaplatz",
		"Blumen im letzten Jahr":                 "PERSON_1 im letzten Jahr",
		"":                                       "",
	} {
		h := Hidden{}
		got := n.Hide(ModeStrict, text, h)
		if got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
		if back, ok := h.Restore(got); !ok || !strings.EqualFold(strings.ReplaceAll(text, "Erikas", "Erika"), back) {
			t.Errorf("%q restored to %q", text, back)
		}
	}
	if got := n.Hide(ModeBalanced, "Erika", Hidden{}); got != "Erika" {
		t.Errorf("balanced keeps names, got %q", got)
	}
	if _, ok := (Hidden{}).Restore("PERSON_7"); ok {
		t.Error("an invented placeholder must be noticed")
	}
	var none *Names
	if got := none.Hide(ModeStrict, "Erika", Hidden{}); got != "Erika" {
		t.Errorf("nil: %q", got)
	}
}
