package studio

import (
	"fmt"
)

// captureCurrentFingerprintAndElements re-reads the hierarchy after a step so
// the critic can compare to the pre-step state. This is a cheap operation
// (no screenshot, no LLM) but gives us verification truth.
func (s *Server) captureCurrentFingerprintAndElements(actx AgentContext) (string, []DiscoveredElement) {
	driver, _, attached := s.session.driverSnapshot()
	if !attached || driver == nil {
		return "", nil
	}
	raw, err := driver.Hierarchy()
	if err != nil {
		return "", nil
	}
	elements, _, _ := parseHierarchy(raw)
	fp := screenFingerprint(elements)
	_ = actx
	return fp, elements
}

func buildVerification(intent, target, preFP, postFP, preScreen, postScreen string, failed bool, errMsg string) map[string]any {
	out := map[string]any{
		"intent":     intent,
		"target":     target,
		"prevScreen": preScreen,
		"postScreen": postScreen,
		"failed":     failed,
	}
	if errMsg != "" {
		out["error"] = errMsg
	}
	changed := preFP != "" && postFP != "" && preFP != postFP
	out["screenChanged"] = changed

	switch {
	case failed:
		out["status"] = "failed"
		out["note"] = "Step failed — try a different selector or use recoveryActions."
	case backIntents[intent] && !changed:
		out["status"] = "broken_back"
		out["note"] = "Back/close did NOT navigate away — the back affordance looks broken on this screen."
	case intent == "tap" && !changed:
		out["status"] = "no_effect"
		out["note"] = "Tap completed but the screen did not change — try a different target or scroll for hidden content."
	case changed:
		out["status"] = "progressed"
		if postScreen != "" && postScreen != preScreen {
			out["note"] = fmt.Sprintf("Navigated to %s.", postScreen)
		} else {
			out["note"] = "Screen state changed."
		}
	default:
		out["status"] = "unknown"
	}
	return out
}

// runUxCritic runs every heuristic finding rule and emits dedupe'd findings
// straight into the session (and onto the live stream) — no LLM tokens needed.
func (s *Server) runUxCritic(session *uxSessionState, m map[string]any, screenKey, fp string, stepFailed bool, stepErr string, emit *agentEmitter, actx AgentContext) {
	if session == nil {
		return
	}

	prevFP := ""
	if v, ok := m["verification"].(map[string]any); ok {
		// post-step path: previous fingerprint was the screen before the step
		// (we already swapped lastFingerprint to post). Pull from history.
		_, hist := session.snapshotFingerprint()
		if len(hist) >= 2 {
			prevFP = hist[len(hist)-2]
		}
		_ = v
	}

	// Collect elements: prefer current observation, fall back to app map.
	elements := elementsFromResult(m)
	if len(elements) == 0 && screenKey != "" {
		if appMap, _, err := s.loadAppMapForContext(actx); err == nil && appMap != nil {
			if entry, ok := appMap.Screens[screenKey]; ok {
				elements = entry.Elements
			}
		}
	}

	visitCount := session.screenVisitCount(screenKey)
	intent, target := session.lastIntent()

	stuck := s.journalStuckState()

	noNewStreak := 0
	session.mu.Lock()
	noNewStreak = session.noNewScreenStreak
	session.mu.Unlock()

	cctx := criticContext{
		screenKey:           screenKey,
		currentFingerprint:  fp,
		previousFingerprint: prevFP,
		elements:            elements,
		visitCount:          visitCount,
		noNewScreenStreak:   noNewStreak,
		lastIntent:          intent,
		lastIntentTarget:    target,
		stepFailed:          stepFailed,
		stepError:           stepErr,
		stuckFailStreak:     stuck.FailStreak,
	}
	findings := runCritic(cctx)
	if len(findings) == 0 {
		return
	}

	emitted := make([]map[string]any, 0, len(findings))
	for _, cf := range findings {
		if !session.tryRecordAutoFinding(cf.DedupeKey) {
			continue
		}
		recorded := session.recordFinding(cf.Severity, cf.Category, screenKey, cf.Description, len(session.findings))
		if emit != nil {
			emit.send(map[string]any{
				"type":    "finding_recorded",
				"finding": recorded,
				"source":  "critic",
			})
			emit.send(map[string]any{
				"type":    "status",
				"phase":   "critic",
				"message": "Bug spotted: " + recorded.Description,
			})
		}
		emitted = append(emitted, map[string]any{
			"severity":    recorded.Severity,
			"category":    recorded.Category,
			"description": recorded.Description,
		})
	}

	if len(emitted) > 0 && m != nil {
		m["criticFindings"] = emitted
	}
	s.persistUxCheckpoint(session, actx)
}

// attachUxPlanner computes the planner snapshot and tucks it into a tool result.
// It also streams a compact `ux_planner` event to the UI so the user can see
// coverage progress in real time.
func (s *Server) attachUxPlanner(m map[string]any, session *uxSessionState, actx AgentContext, screenKey string) plannerStatus {
	appMap, _, _ := s.loadAppMapForContext(actx)
	status := computePlannerStatus(session, appMap, screenKey)
	if m != nil {
		attachPlannerStatus(m, status)
	}
	if status.Saturated && session != nil {
		session.mu.Lock()
		alreadyFinished := session.finished
		session.mu.Unlock()
		if !alreadyFinished && m != nil {
			m["finishHint"] = status.StopReason
		}
	}
	return status
}

func (s *Server) attachUxPlannerWithElements(m map[string]any, session *uxSessionState, actx AgentContext, screenKey string, elements []DiscoveredElement) plannerStatus {
	status := s.attachUxPlanner(m, session, actx, screenKey)
	// Surface a few quick tap hints from live elements when the app map hasn't
	// been refreshed yet — the model can act without another observe call.
	if m != nil && len(elements) > 0 {
		if _, has := m["tapSuggestions"]; !has {
			m["liveTapSuggestions"] = buildTapSuggestions(elements, 8)
		}
	}
	return status
}

// emitPlannerStatus streams the compact planner snapshot to the UI so the user
// sees coverage progress and saturation hints update live.
func emitPlannerStatus(emit *agentEmitter, status plannerStatus) {
	if emit == nil {
		return
	}
	if len(status.VisitedScreens) == 0 && len(status.UnvisitedTargets) == 0 &&
		status.CoveragePct == 0 && status.NoNewScreenSteps == 0 && status.Hint == "" {
		return
	}
	emit.send(map[string]any{
		"type":    "ux_planner",
		"planner": status,
	})
}

func elementsFromResult(m map[string]any) []DiscoveredElement {
	if m == nil {
		return nil
	}
	if v, ok := m["elements"].([]DiscoveredElement); ok {
		return v
	}
	if v, ok := m["screenElements"].([]DiscoveredElement); ok {
		return v
	}
	return nil
}
