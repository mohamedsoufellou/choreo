package studio

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

type UxExploreMode string

const (
	UxModeOpen       UxExploreMode = "open"
	UxModeMission    UxExploreMode = "mission"
	UxModeDeepReview UxExploreMode = "deep_review"
	UxModeTurbo      UxExploreMode = "turbo"
)

type UxFindingSeverity string

const (
	UxSeverityBlocker  UxFindingSeverity = "blocker"
	UxSeverityMajor    UxFindingSeverity = "major"
	UxSeverityMinor    UxFindingSeverity = "minor"
	UxSeverityPositive UxFindingSeverity = "positive"
)

type UxFinding struct {
	ID          string            `json:"id" yaml:"id"`
	Severity    UxFindingSeverity `json:"severity" yaml:"severity"`
	Category    string            `json:"category" yaml:"category"`
	Screen      string            `json:"screen,omitempty" yaml:"screen,omitempty"`
	Description string            `json:"description" yaml:"description"`
	StepIndex   int               `json:"stepIndex,omitempty" yaml:"stepIndex,omitempty"`
	RecordedAt  string            `json:"recordedAt,omitempty" yaml:"recordedAt,omitempty"`
}

type UxHelpRequest struct {
	ID         string `json:"id" yaml:"id"`
	Kind       string `json:"kind" yaml:"kind"`
	Question   string `json:"question" yaml:"question"`
	Answer     string `json:"answer,omitempty" yaml:"answer,omitempty"`
	RecordedAt string `json:"recordedAt,omitempty" yaml:"recordedAt,omitempty"`
}

type UxScores struct {
	Overall   int `json:"overall" yaml:"overall"`
	Coverage  int `json:"coverage" yaml:"coverage"`
	Stability int `json:"stability" yaml:"stability"`
	Friction  int `json:"friction" yaml:"friction"`
	Clarity   int `json:"clarity" yaml:"clarity"`
}

type UxMetrics struct {
	ScreensVisited int `json:"screensVisited" yaml:"screensVisited"`
	StepsTaken     int `json:"stepsTaken" yaml:"stepsTaken"`
	StuckEvents    int `json:"stuckEvents" yaml:"stuckEvents"`
	HelpRequests   int `json:"helpRequests" yaml:"helpRequests"`
	BackCount      int `json:"backCount" yaml:"backCount"`
	StepFailures   int `json:"stepFailures" yaml:"stepFailures"`
}

type UxReport struct {
	SessionID    string          `json:"sessionId" yaml:"sessionId"`
	AppID        string          `json:"appId" yaml:"appId"`
	Mission      string          `json:"mission,omitempty" yaml:"mission,omitempty"`
	Mode         string          `json:"mode" yaml:"mode"`
	StartedAt    string          `json:"startedAt" yaml:"startedAt"`
	EndedAt      string          `json:"endedAt" yaml:"endedAt"`
	DurationMs   int64           `json:"durationMs" yaml:"durationMs"`
	Scores       UxScores        `json:"scores" yaml:"scores"`
	Findings     []UxFinding     `json:"findings" yaml:"findings"`
	HelpRequests []UxHelpRequest `json:"helpRequests" yaml:"helpRequests"`
	Metrics      UxMetrics       `json:"metrics" yaml:"metrics"`
	Summary      string          `json:"summary,omitempty" yaml:"summary,omitempty"`
	Status       string          `json:"status,omitempty" yaml:"status,omitempty"` // in_progress | complete
	File         string          `json:"file,omitempty" yaml:"-"`
}

type uxSessionState struct {
	mu             sync.Mutex
	sessionID      string
	appID          string
	mission        string
	mode           UxExploreMode
	turbo          bool
	startedAt      time.Time
	findings       []UxFinding
	helpRequests   []UxHelpRequest
	visitedScreens map[string]bool
	screenLoops    map[string]int
	metrics        UxMetrics
	scores         UxScores
	finished       bool
	summary        string
	findingSeq     int

	// Smart-exploration tracking (no LLM cost) — used by ux_critic + ux_planner.
	lastFingerprint        string         // fingerprint of the previously observed screen
	lastScreenKey          string         // screen key tracked by the session
	lastActionIntent       string         // human-readable intent of the last step ("back", "tap", etc.)
	lastActionTarget       string         // tap target (text or id) for verification
	stepsSinceNewScreen    int            // steps taken without discovering a new screen
	fingerprintHistory     []string       // bounded history of recent fingerprints
	autoFindingFingerprint map[string]int // dedupe key -> finding count, prevents repeat findings
	noNewScreenStreak      int            // consecutive perform_steps that did not reach a new screen
}

func (u *uxSessionState) isDeepReview() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.mode == UxModeDeepReview
}

func (u *uxSessionState) isTurbo() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.mode == UxModeDeepReview {
		return false
	}
	return u.turbo || u.mode == UxModeTurbo
}

func parseUxExploreMode(raw string, mission string) UxExploreMode {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "deep_review", "deep-review", "bug_hunt", "bughunt", "bug-hunt":
		return UxModeDeepReview
	case "turbo", "fast":
		return UxModeTurbo
	case "mission":
		return UxModeMission
	case "open":
		return UxModeOpen
	}
	if strings.TrimSpace(mission) != "" {
		return UxModeMission
	}
	return UxModeOpen
}

func newUxSession(appID, mission string, mode UxExploreMode, turbo bool) *uxSessionState {
	if mode == "" {
		mode = UxModeOpen
	}
	if mode == UxModeTurbo {
		turbo = true
		mode = UxModeOpen
		if strings.TrimSpace(mission) != "" {
			mode = UxModeMission
		}
	}
	return &uxSessionState{
		sessionID:              fmt.Sprintf("ux-%d", time.Now().UnixNano()),
		appID:                  appID,
		mission:                mission,
		mode:                   mode,
		turbo:                  turbo,
		startedAt:              time.Now().UTC(),
		visitedScreens:         map[string]bool{},
		screenLoops:            map[string]int{},
		autoFindingFingerprint: map[string]int{},
	}
}

func (u *uxSessionState) recordFinding(severity UxFindingSeverity, category, screen, description string, stepIndex int) UxFinding {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.findingSeq++
	f := UxFinding{
		ID:          fmt.Sprintf("f-%d", u.findingSeq),
		Severity:    severity,
		Category:    category,
		Screen:      screen,
		Description: description,
		StepIndex:   stepIndex,
		RecordedAt:  time.Now().UTC().Format(time.RFC3339),
	}
	u.findings = append(u.findings, f)
	return f
}

func (u *uxSessionState) recordHelp(kind, question, answer string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.metrics.HelpRequests++
	u.helpRequests = append(u.helpRequests, UxHelpRequest{
		ID:         fmt.Sprintf("h-%d", len(u.helpRequests)+1),
		Kind:       kind,
		Question:   question,
		Answer:     answer,
		RecordedAt: time.Now().UTC().Format(time.RFC3339),
	})
}

func (u *uxSessionState) noteScreen(screenKey string) {
	if screenKey == "" {
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if !u.visitedScreens[screenKey] {
		u.visitedScreens[screenKey] = true
		u.metrics.ScreensVisited = len(u.visitedScreens)
		u.noNewScreenStreak = 0
	}
	u.screenLoops[screenKey]++
	u.lastScreenKey = screenKey
}

// noteFingerprint records the latest screen fingerprint and keeps a bounded
// history. Used by the critic to detect frozen / unchanged screens.
func (u *uxSessionState) noteFingerprint(fp string) {
	if fp == "" {
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.lastFingerprint = fp
	u.fingerprintHistory = append(u.fingerprintHistory, fp)
	if len(u.fingerprintHistory) > 16 {
		u.fingerprintHistory = u.fingerprintHistory[len(u.fingerprintHistory)-16:]
	}
}

func (u *uxSessionState) snapshotFingerprint() (last string, history []string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.lastFingerprint, append([]string(nil), u.fingerprintHistory...)
}

// rememberActionIntent records the model's most recent perform_step intent
// (e.g. "back", "tap:Login") so the critic can verify it actually happened.
func (u *uxSessionState) rememberActionIntent(intent, target string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.lastActionIntent = intent
	u.lastActionTarget = target
}

func (u *uxSessionState) lastIntent() (string, string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.lastActionIntent, u.lastActionTarget
}

func (u *uxSessionState) bumpNoNewScreenStreak(progressed bool) int {
	u.mu.Lock()
	defer u.mu.Unlock()
	if progressed {
		u.noNewScreenStreak = 0
	} else {
		u.noNewScreenStreak++
	}
	return u.noNewScreenStreak
}

// tryRecordAutoFinding deduplicates findings keyed by (severity, category, screen).
// Returns true the first time a given key is recorded, allowing the critic to
// skip repeating identical observations.
func (u *uxSessionState) tryRecordAutoFinding(key string) bool {
	if key == "" {
		return false
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.autoFindingFingerprint == nil {
		u.autoFindingFingerprint = map[string]int{}
	}
	if u.autoFindingFingerprint[key] > 0 {
		u.autoFindingFingerprint[key]++
		return false
	}
	u.autoFindingFingerprint[key] = 1
	return true
}

func (u *uxSessionState) screenVisitCount(screenKey string) int {
	if screenKey == "" {
		return 0
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.screenLoops[screenKey]
}

func (u *uxSessionState) visitedScreenList() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	out := make([]string, 0, len(u.visitedScreens))
	for k := range u.visitedScreens {
		out = append(out, k)
	}
	return out
}

func (u *uxSessionState) noteStep(action string, failed bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.metrics.StepsTaken++
	if failed {
		u.metrics.StepFailures++
	}
	if action == "back" {
		u.metrics.BackCount++
	}
}

func (u *uxSessionState) noteStuck() {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.metrics.StuckEvents++
}

func (u *uxSessionState) setFinished(summary string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.finished = true
	u.summary = summary
}

func (u *uxSessionState) isFinished() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.finished
}

func (u *uxSessionState) snapshot() (UxScores, UxMetrics, []UxFinding, []UxHelpRequest, bool, string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	findings := append([]UxFinding(nil), u.findings...)
	help := append([]UxHelpRequest(nil), u.helpRequests...)
	return u.scores, u.metrics, findings, help, u.finished, u.summary
}

func (u *uxSessionState) setScores(sc UxScores) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.scores = sc
}

func (u *uxSessionState) buildReport(root string, summary string) *UxReport {
	u.mu.Lock()
	defer u.mu.Unlock()
	ended := time.Now().UTC()
	return &UxReport{
		SessionID:    u.sessionID,
		AppID:        u.appID,
		Mission:      u.mission,
		Mode:         string(u.mode),
		StartedAt:    u.startedAt.Format(time.RFC3339),
		EndedAt:      ended.Format(time.RFC3339),
		DurationMs:   ended.Sub(u.startedAt).Milliseconds(),
		Scores:       u.scores,
		Findings:     append([]UxFinding(nil), u.findings...),
		HelpRequests: append([]UxHelpRequest(nil), u.helpRequests...),
		Metrics:      u.metrics,
		Summary:      summary,
		Status:       "in_progress",
	}
}

func (u *uxSessionState) buildFinalReport(root string, summary string) *UxReport {
	r := u.buildReport(root, summary)
	r.Status = "complete"
	return r
}
