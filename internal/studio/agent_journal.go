package studio

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
)

const (
	defaultAgentMaxExploreSteps = 30
	defaultUxMaxExploreSteps    = 60
	defaultUxDeepReviewSteps    = 90
	agentMaxExploreStepsCap     = 256
	agentStuckReadOnlyThreshold = 2
	uxAgentMaxTokens            = 4096
	uxTurboAgentMaxTokens       = 1024
)

type recordedStep struct {
	YAML string `json:"yaml"`
	Desc string `json:"desc"`
}

type agentJournalState struct {
	mu              sync.Mutex
	steps           []recordedStep
	exploreCount    int
	lastScreenKey   string
	lastAction      string
	screenshotCount int
	readOnlyScreen  string
	readOnlyStreak  int
	failScreen      string
	failStreak      int
	lastFailedStep  string
}

func (s *Server) resetAgentJournal() {
	s.agentJournal.mu.Lock()
	defer s.agentJournal.mu.Unlock()
	s.agentJournal.steps = nil
	s.agentJournal.exploreCount = 0
	s.agentJournal.lastScreenKey = ""
	s.agentJournal.lastAction = ""
	s.agentJournal.screenshotCount = 0
	s.agentJournal.readOnlyScreen = ""
	s.agentJournal.readOnlyStreak = 0
	s.agentJournal.failScreen = ""
	s.agentJournal.failStreak = 0
	s.agentJournal.lastFailedStep = ""
}

func (s *Server) journalSetLastScreenKey(key string) {
	s.agentJournal.mu.Lock()
	defer s.agentJournal.mu.Unlock()
	s.agentJournal.lastScreenKey = key
}

func (s *Server) journalLastScreenKey() string {
	s.agentJournal.mu.Lock()
	defer s.agentJournal.mu.Unlock()
	return s.agentJournal.lastScreenKey
}

func (s *Server) journalSetLastAction(action string) {
	s.agentJournal.mu.Lock()
	defer s.agentJournal.mu.Unlock()
	s.agentJournal.lastAction = action
}

func (s *Server) journalLastAction() string {
	s.agentJournal.mu.Lock()
	defer s.agentJournal.mu.Unlock()
	return s.agentJournal.lastAction
}

func (s *Server) journalRecord(yaml, desc string) {
	s.agentJournal.mu.Lock()
	defer s.agentJournal.mu.Unlock()
	s.agentJournal.steps = append(s.agentJournal.steps, recordedStep{YAML: yaml, Desc: desc})
}

func (s *Server) journalSteps() []recordedStep {
	s.agentJournal.mu.Lock()
	defer s.agentJournal.mu.Unlock()
	out := make([]recordedStep, len(s.agentJournal.steps))
	copy(out, s.agentJournal.steps)
	return out
}

func uxMaxExploreSteps() int {
	v := strings.TrimSpace(os.Getenv("CHOREO_UX_MAX_EXPLORE_STEPS"))
	if v == "" {
		v = strings.TrimSpace(os.Getenv("CHOREO_AGENT_MAX_EXPLORE_STEPS"))
	}
	if v == "" {
		return defaultUxMaxExploreSteps
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return defaultUxMaxExploreSteps
	}
	if n > agentMaxExploreStepsCap {
		return agentMaxExploreStepsCap
	}
	return n
}

func uxMaxExploreStepsForMode(mode UxExploreMode) int {
	base := uxMaxExploreSteps()
	if mode == UxModeDeepReview && base < defaultUxDeepReviewSteps {
		return defaultUxDeepReviewSteps
	}
	return base
}

func agentMaxTokensForTurbo(turbo bool) int {
	if turbo {
		return uxTurboAgentMaxTokens
	}
	return agentMaxTokens
}

func uxAgentMaxTokensForSession(session *uxSessionState) int {
	if session != nil && session.isTurbo() {
		return uxTurboAgentMaxTokens
	}
	return uxAgentMaxTokens
}

func (s *Server) journalIncrementExplore() (int, error) {
	s.agentJournal.mu.Lock()
	defer s.agentJournal.mu.Unlock()
	s.agentJournal.exploreCount++
	limit := agentMaxExploreSteps()
	s.uxExploreMu.Lock()
	if s.uxExploreActive {
		limit = uxMaxExploreStepsForMode(s.uxExploreMode)
	}
	s.uxExploreMu.Unlock()
	if s.agentJournal.exploreCount > limit {
		return s.agentJournal.exploreCount, fmt.Errorf("%w (limit %d) — use get_recorded_steps and submit_flow_spec with recorded steps, or ask the user to continue in a new message; set CHOREO_AGENT_MAX_EXPLORE_STEPS to raise the limit", errExploreBudgetExceeded, limit)
	}
	return s.agentJournal.exploreCount, nil
}

func agentMaxExploreSteps() int {
	v := strings.TrimSpace(os.Getenv("CHOREO_AGENT_MAX_EXPLORE_STEPS"))
	if v == "" {
		return defaultAgentMaxExploreSteps
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return defaultAgentMaxExploreSteps
	}
	if n > agentMaxExploreStepsCap {
		return agentMaxExploreStepsCap
	}
	return n
}
