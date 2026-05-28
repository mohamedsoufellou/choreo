package studio

import (
	"net/http"
	"strings"
	"sync"
)

type uxActiveRunState struct {
	session *uxSessionState
	actx    AgentContext
	steerMu sync.Mutex
	steer   []string
}

var (
	uxActiveRunMu sync.Mutex
	activeUxRun   *uxActiveRunState
)

func setUxActiveRun(session *uxSessionState, actx AgentContext) {
	uxActiveRunMu.Lock()
	defer uxActiveRunMu.Unlock()
	activeUxRun = &uxActiveRunState{session: session, actx: actx}
}

func clearUxActiveRun() {
	uxActiveRunMu.Lock()
	defer uxActiveRunMu.Unlock()
	activeUxRun = nil
}

func enqueueUxSteerMessage(message string) bool {
	msg := strings.TrimSpace(message)
	if msg == "" {
		return false
	}
	uxActiveRunMu.Lock()
	defer uxActiveRunMu.Unlock()
	if activeUxRun == nil {
		return false
	}
	activeUxRun.steerMu.Lock()
	activeUxRun.steer = append(activeUxRun.steer, msg)
	activeUxRun.steerMu.Unlock()
	return true
}

func drainUxSteerMessages() []string {
	uxActiveRunMu.Lock()
	run := activeUxRun
	uxActiveRunMu.Unlock()
	if run == nil {
		return nil
	}
	run.steerMu.Lock()
	defer run.steerMu.Unlock()
	if len(run.steer) == 0 {
		return nil
	}
	out := append([]string(nil), run.steer...)
	run.steer = nil
	return out
}

func (s *Server) finalizeInterruptedUxSession(
	r *http.Request,
	session *uxSessionState,
	actx AgentContext,
	provider, model, apiKey string,
	emit *agentEmitter,
) {
	if session == nil {
		return
	}
	if session.isFinished() {
		return
	}

	knownScreens := 0
	if m, _, err := s.loadAppMapForContext(actx); err == nil && m != nil {
		knownScreens = len(m.Screens)
	}
	scores := computeUxScores(session, knownScreens)
	session.setScores(scores)

	_, _, findings, _, finished, existingSummary := session.snapshot()
	if finished {
		return
	}

	summary := strings.TrimSpace(existingSummary)
	report := session.buildReport(s.opts.RootDir, summary)
	report.Scores = scores
	report.Status = "in_progress"

	if summary == "" && len(findings) > 0 {
		llmSummary, clarity := s.generateUxLLMSummary(r, provider, model, apiKey, report)
		if llmSummary != "" {
			summary = llmSummary
			report.Summary = summary
		}
		if clarity > 0 {
			scores.Clarity = clarity
			scores.Overall = (scores.Coverage + scores.Stability + scores.Friction + clarity) / 4
			report.Scores = scores
			session.setScores(scores)
		}
	}

	if summary != "" {
		session.setFinished(summary)
	}

	path, _ := saveUxReport(s.opts.RootDir, report)
	if emit != nil && summary != "" {
		emit.send(map[string]any{
			"type":      "ux_summary",
			"summary":   summary,
			"sessionId": report.SessionID,
			"scores":    report.Scores,
			"file":      path,
		})
	}
}
