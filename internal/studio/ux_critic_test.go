package studio

import (
	"strings"
	"testing"
)

func TestCriticDetectsBrokenBack(t *testing.T) {
	findings := runCritic(criticContext{
		screenKey:           "details",
		currentFingerprint:  "abc",
		previousFingerprint: "abc",
		lastIntent:          "back",
	})
	if !hasCategory(findings, "back_button_broken") {
		t.Fatalf("expected back_button_broken finding, got %+v", findings)
	}
	if !hasSeverity(findings, UxSeverityBlocker) {
		t.Fatalf("broken back should be blocker, got %+v", findings)
	}
}

func TestCriticDetectsNoEffectTap(t *testing.T) {
	findings := runCritic(criticContext{
		screenKey:           "home",
		currentFingerprint:  "x",
		previousFingerprint: "x",
		lastIntent:          "tap",
		lastIntentTarget:    "Subscribe",
		elements: []DiscoveredElement{
			{Text: "Subscribe"},
			{Text: "Settings"},
		},
	})
	if !hasCategory(findings, "no_effect") {
		t.Fatalf("expected no_effect finding, got %+v", findings)
	}
}

func TestCriticSkipsNoEffectWhenLoadingShown(t *testing.T) {
	findings := runCritic(criticContext{
		screenKey:           "home",
		currentFingerprint:  "x",
		previousFingerprint: "x",
		lastIntent:          "tap",
		lastIntentTarget:    "Subscribe",
		elements: []DiscoveredElement{
			{Text: "Loading…"},
			{ID: "progressBar"},
		},
	})
	if hasCategory(findings, "no_effect") {
		t.Fatalf("should skip no_effect when spinner is visible, got %+v", findings)
	}
}

func TestCriticDetectsErrorScreen(t *testing.T) {
	cases := []string{
		"Something went wrong",
		"No internet connection",
		"Couldn't load this page",
		"Server error 503",
	}
	for _, text := range cases {
		findings := runCritic(criticContext{
			screenKey: "x",
			elements:  []DiscoveredElement{{Text: text}, {Text: "Retry"}},
		})
		if !hasCategory(findings, "error_screen") && !hasCategory(findings, "recoverable_error") {
			t.Fatalf("expected error/recoverable finding for %q, got %+v", text, findings)
		}
	}
}

func TestCriticEscalatesCrash(t *testing.T) {
	findings := runCritic(criticContext{
		screenKey: "x",
		elements:  []DiscoveredElement{{Text: "The application has stopped responding"}},
	})
	if !hasSeverity(findings, UxSeverityBlocker) {
		t.Fatalf("crash should escalate to blocker, got %+v", findings)
	}
}

func TestCriticDetectsNavigationLoop(t *testing.T) {
	findings := runCritic(criticContext{
		screenKey:  "settings",
		visitCount: 5,
	})
	if !hasCategory(findings, "navigation_loop") {
		t.Fatalf("expected navigation_loop, got %+v", findings)
	}
}

func TestCriticDetectsDeadEnd(t *testing.T) {
	findings := runCritic(criticContext{
		screenKey: "empty",
		elements:  []DiscoveredElement{},
	})
	if !hasCategory(findings, "dead_end") {
		t.Fatalf("expected dead_end finding, got %+v", findings)
	}
}

func TestCriticDetectsUnlabeled(t *testing.T) {
	elements := []DiscoveredElement{
		{Role: "button"},
		{Role: "button"},
		{Role: "button"},
		{Role: "button"},
		{Role: "button"},
		{Text: "Save"},
		{Text: "Cancel"},
	}
	findings := runCritic(criticContext{
		screenKey: "form",
		elements:  elements,
	})
	if !hasCategory(findings, "unlabeled_controls") {
		t.Fatalf("expected unlabeled_controls finding, got %+v", findings)
	}
}

func TestCriticDetectsStuckFlow(t *testing.T) {
	findings := runCritic(criticContext{
		screenKey:         "checkout",
		noNewScreenStreak: 7,
	})
	if !hasCategory(findings, "no_progress") {
		t.Fatalf("expected no_progress finding, got %+v", findings)
	}
}

func TestClassifyStepIntent(t *testing.T) {
	cases := []struct {
		yaml         string
		wantIntent   string
		wantTargetIn string
	}{
		{"- back", "back", ""},
		{`- tapOn: "Login"`, "tap", "Login"},
		{`- tapOn: "Cancel"`, "cancel", "Cancel"},
		{`- tapOn: {id: "close_btn", text: "Close"}`, "close", "Close"},
		{"- scroll", "scroll", ""},
		{`- inputText: "hello"`, "input", "hello"},
	}
	for _, c := range cases {
		intent, target := classifyStepIntent(c.yaml)
		if intent != c.wantIntent {
			t.Errorf("%q: intent = %q, want %q", c.yaml, intent, c.wantIntent)
		}
		if c.wantTargetIn != "" && !strings.Contains(target, c.wantTargetIn) {
			t.Errorf("%q: target = %q, want contains %q", c.yaml, target, c.wantTargetIn)
		}
	}
}

func TestPlannerSuggestsUnvisited(t *testing.T) {
	session := newUxSession("com.test", "", UxModeOpen, false)
	session.noteScreen("home")
	m := &AppMap{
		Screens: map[string]ScreenEntry{
			"home":     {Elements: []DiscoveredElement{{Text: "Login"}}},
			"settings": {Elements: []DiscoveredElement{{Text: "Profile"}}},
			"profile":  {Elements: []DiscoveredElement{{Text: "Edit"}}},
		},
		Nav: []NavEdge{
			{From: "home", Step: "tapOn:Settings", To: "settings"},
		},
	}
	status := computePlannerStatus(session, m, "home")
	if len(status.UnvisitedTargets) < 2 {
		t.Fatalf("expected unvisited targets to include settings + profile, got %+v", status.UnvisitedTargets)
	}
	// settings should be ranked first (reachable from current screen).
	if status.UnvisitedTargets[0].Screen != "settings" {
		t.Errorf("expected settings first, got %s", status.UnvisitedTargets[0].Screen)
	}
}

func TestPlannerDetectsSaturation(t *testing.T) {
	session := newUxSession("com.test", "", UxModeOpen, false)
	for _, k := range []string{"home", "settings", "profile", "feed", "cart"} {
		session.noteScreen(k)
	}
	for i := 0; i < 8; i++ {
		session.bumpNoNewScreenStreak(false)
	}
	m := &AppMap{
		Screens: map[string]ScreenEntry{
			"home":     {},
			"settings": {},
			"profile":  {},
			"feed":     {},
			"cart":     {},
		},
	}
	status := computePlannerStatus(session, m, "feed")
	if !status.Saturated {
		t.Fatalf("expected saturated planner status, got %+v", status)
	}
}

func hasCategory(findings []criticFinding, cat string) bool {
	for _, f := range findings {
		if f.Category == cat {
			return true
		}
	}
	return false
}

func hasSeverity(findings []criticFinding, sev UxFindingSeverity) bool {
	for _, f := range findings {
		if f.Severity == sev {
			return true
		}
	}
	return false
}
