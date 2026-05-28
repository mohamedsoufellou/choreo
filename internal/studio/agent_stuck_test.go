package studio

import "testing"

func TestIsNavigationRecoveryElement(t *testing.T) {
	cases := []struct {
		text string
		want bool
	}{
		{"Go back", true},
		{"Back", true},
		{"Cancel", true},
		{"Close", true},
		{"Chicken", false},
		{"Proceed to checkout", false},
	}
	for _, tc := range cases {
		got := isNavigationRecoveryElement(DiscoveredElement{Text: tc.text, ID: tc.text})
		if got != tc.want {
			t.Fatalf("text=%q got=%v want=%v", tc.text, got, tc.want)
		}
	}
}

func TestBuildRecoveryActionsIncludesBack(t *testing.T) {
	elements := []DiscoveredElement{
		{Text: "Go back", ID: "Go back", Role: "Button"},
		{Text: "Checkout", ID: "Checkout"},
	}
	m := &AppMap{
		Nav: []NavEdge{{From: "home", Step: "tapOn: Shop", To: "checkout"}},
	}
	actions := buildRecoveryActions(elements, m, "checkout")
	if len(actions) < 2 {
		t.Fatalf("expected recovery actions, got %v", actions)
	}
	if actions[0]["action"] != "back" {
		t.Fatalf("expected system back first, got %v", actions[0])
	}
	foundGoBack := false
	for _, a := range actions {
		if a["label"] == "Go back" {
			foundGoBack = true
		}
	}
	if !foundGoBack {
		t.Fatalf("expected Go back tap in actions: %v", actions)
	}
}

func TestPrioritizeInteractiveElements(t *testing.T) {
	els := []DiscoveredElement{
		{Text: "Buy now"},
		{Text: "Go back"},
		{Text: "Cart"},
	}
	sorted := prioritizeInteractiveElements(els)
	if sorted[0].Text != "Go back" {
		t.Fatalf("expected nav first, got %q", sorted[0].Text)
	}
}

func TestJournalStuckDetection(t *testing.T) {
	s := testServerWithDriver(t, &agentMockDriver{})
	s.resetAgentJournal()
	s.journalSetLastScreenKey("checkout")

	st1 := s.journalNoteReadOnlyTool("checkout")
	if st1.ReadOnlyStreak != 1 {
		t.Fatalf("streak=%d", st1.ReadOnlyStreak)
	}
	st2 := s.journalNoteReadOnlyTool("checkout")
	if st2.ReadOnlyStreak != 2 {
		t.Fatalf("streak=%d", st2.ReadOnlyStreak)
	}

	out := map[string]any{}
	attachScreenContext(out, nil, nil, "checkout", &st2)
	if out["stuck"] != true {
		t.Fatalf("expected stuck flag: %v", out)
	}

	s.journalNoteProgress("home")
	st3 := s.journalStuckState()
	if st3.ReadOnlyStreak != 0 {
		t.Fatalf("expected reset streak, got %d", st3.ReadOnlyStreak)
	}
}
