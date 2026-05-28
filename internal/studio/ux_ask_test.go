package studio

import "testing"

func TestNormalizeUxAskKind(t *testing.T) {
	cases := map[string]string{
		"":              "manual_action",
		"MANUAL_ACTION": "manual_action",
		"manual-action": "manual_action",
		"manual action": "manual_action",
		"Confirm":       "confirm",
		"confirmation":  "confirm",
		"free_form":     "freeform",
		"nonsense":      "manual_action",
	}
	for input, want := range cases {
		if got := normalizeUxAskKind(input); got != want {
			t.Errorf("normalizeUxAskKind(%q)=%q want %q", input, got, want)
		}
	}
}
