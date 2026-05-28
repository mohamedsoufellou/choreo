package studio

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

func computeUxScores(session *uxSessionState, knownScreenCount int) UxScores {
	_, metrics, findings, _, _, _ := session.snapshot()

	coverage := scoreCoverage(metrics.ScreensVisited, knownScreenCount)
	stability := scoreStability(metrics)
	friction := scoreFriction(metrics, session)
	clarity := scoreClarity(findings)

	overall := int(math.Round(float64(coverage+stability+friction+clarity) / 4.0))
	if overall < 0 {
		overall = 0
	}
	if overall > 100 {
		overall = 100
	}

	return UxScores{
		Overall:   overall,
		Coverage:  coverage,
		Stability: stability,
		Friction:  friction,
		Clarity:   clarity,
	}
}

func scoreCoverage(visited, known int) int {
	if visited <= 0 {
		return 0
	}
	denom := known
	if denom < visited {
		denom = visited
	}
	if denom <= 0 {
		return 50
	}
	pct := float64(visited) / float64(denom) * 100
	if pct > 100 {
		pct = 100
	}
	return int(pct)
}

func scoreStability(m UxMetrics) int {
	score := 100
	score -= m.StepFailures * 8
	score -= m.StuckEvents * 12
	if score < 0 {
		score = 0
	}
	return score
}

func scoreFriction(m UxMetrics, session *uxSessionState) int {
	score := 100
	score -= m.BackCount * 3
	if m.StepsTaken > 0 && m.ScreensVisited > 0 {
		ratio := float64(m.StepsTaken) / float64(m.ScreensVisited)
		if ratio > 6 {
			score -= int((ratio - 6) * 5)
		}
	}
	session.mu.Lock()
	loopPenalty := 0
	for _, count := range session.screenLoops {
		if count > 3 {
			loopPenalty += (count - 3) * 4
		}
	}
	session.mu.Unlock()
	score -= loopPenalty
	if score < 0 {
		score = 0
	}
	return score
}

func scoreClarity(findings []UxFinding) int {
	if len(findings) == 0 {
		return 75
	}
	score := 100
	for _, f := range findings {
		switch f.Severity {
		case UxSeverityBlocker:
			score -= 20
		case UxSeverityMajor:
			score -= 10
		case UxSeverityMinor:
			score -= 4
		case UxSeverityPositive:
			score += 3
		}
	}
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	return score
}

func buildUxSummaryPrompt(report *UxReport) string {
	var b strings.Builder
	b.WriteString("Write a concise UX audit summary (3-5 sentences) and assign a clarity score 0-100.\n")
	b.WriteString("Respond as JSON: {\"summary\":\"...\",\"clarity\":72}\n\n")
	b.WriteString(fmt.Sprintf("App: %s, Mode: %s\n", report.AppID, report.Mode))
	if report.Mission != "" {
		b.WriteString(fmt.Sprintf("Mission: %s\n", report.Mission))
	}
	b.WriteString(fmt.Sprintf("Scores — coverage:%d stability:%d friction:%d\n", report.Scores.Coverage, report.Scores.Stability, report.Scores.Friction))
	b.WriteString(fmt.Sprintf("Metrics — screens:%d steps:%d stuck:%d failures:%d\n", report.Metrics.ScreensVisited, report.Metrics.StepsTaken, report.Metrics.StuckEvents, report.Metrics.StepFailures))
	b.WriteString("\nFindings:\n")
	for _, f := range report.Findings {
		b.WriteString(fmt.Sprintf("- [%s/%s] %s", f.Severity, f.Category, f.Description))
		if f.Screen != "" {
			b.WriteString(fmt.Sprintf(" (%s)", f.Screen))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func parseUxSummaryResponse(text string) (string, int) {
	text = strings.TrimSpace(text)
	var parsed struct {
		Summary string `json:"summary"`
		Clarity int    `json:"clarity"`
	}
	if err := jsonUnmarshalLoose(text, &parsed); err == nil && parsed.Summary != "" {
		clarity := parsed.Clarity
		if clarity < 0 {
			clarity = 0
		}
		if clarity > 100 {
			clarity = 100
		}
		return parsed.Summary, clarity
	}
	if text != "" {
		return text, 0
	}
	return "Exploration completed.", 0
}

func jsonUnmarshalLoose(text string, v any) error {
	text = strings.TrimSpace(text)
	if i := strings.Index(text, "{"); i >= 0 {
		if j := strings.LastIndex(text, "}"); j > i {
			text = text[i : j+1]
		}
	}
	return json.Unmarshal([]byte(text), v)
}
