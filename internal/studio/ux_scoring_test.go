package studio

import "testing"

func TestScoreCoverage(t *testing.T) {
	if got := scoreCoverage(5, 10); got != 50 {
		t.Fatalf("expected 50, got %d", got)
	}
	if got := scoreCoverage(8, 5); got != 100 {
		t.Fatalf("expected 100 when visited exceeds known, got %d", got)
	}
}

func TestScoreStability(t *testing.T) {
	got := scoreStability(UxMetrics{StepFailures: 2, StuckEvents: 1})
	if got != 72 {
		t.Fatalf("expected 72, got %d", got)
	}
}

func TestComputeUxScores(t *testing.T) {
	s := newUxSession("com.test", "", UxModeOpen, false)
	s.noteScreen("home")
	s.noteScreen("cart")
	s.noteStep("tapOn", false)
	s.recordFinding(UxSeverityMinor, "confusion", "home", "unclear CTA", 0)

	scores := computeUxScores(s, 4)
	if scores.Overall <= 0 || scores.Overall > 100 {
		t.Fatalf("unexpected overall %d", scores.Overall)
	}
	if scores.Coverage != 50 {
		t.Fatalf("expected coverage 50, got %d", scores.Coverage)
	}
}
