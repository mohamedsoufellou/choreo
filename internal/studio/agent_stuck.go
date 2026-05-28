package studio

import (
	"fmt"
	"regexp"
	"strings"
)

var navRecoveryLabelPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)^back$`),
	regexp.MustCompile(`(?i)^go\s+back$`),
	regexp.MustCompile(`(?i)\bback\b`),
	regexp.MustCompile(`(?i)\bcancel\b`),
	regexp.MustCompile(`(?i)\bclose\b`),
	regexp.MustCompile(`(?i)\bdismiss\b`),
	regexp.MustCompile(`(?i)\bdone\b`),
	regexp.MustCompile(`(?i)^←`),
	regexp.MustCompile(`(?i)^x$`),
}

func isNavigationRecoveryElement(el DiscoveredElement) bool {
	label := strings.TrimSpace(el.Text)
	if label == "" {
		label = strings.TrimSpace(el.ID)
	}
	if label == "" {
		return false
	}
	for _, re := range navRecoveryLabelPatterns {
		if re.MatchString(label) {
			return true
		}
	}
	return false
}

func prioritizeInteractiveElements(elements []DiscoveredElement) []DiscoveredElement {
	if len(elements) == 0 {
		return elements
	}
	nav := make([]DiscoveredElement, 0, 4)
	rest := make([]DiscoveredElement, 0, len(elements))
	for _, el := range elements {
		if isNavigationRecoveryElement(el) {
			nav = append(nav, el)
		} else {
			rest = append(rest, el)
		}
	}
	return append(nav, rest...)
}

func buildRecoveryActions(elements []DiscoveredElement, m *AppMap, screenKey string) []map[string]string {
	out := make([]map[string]string, 0, 4)

	// System back is always available during exploration.
	out = append(out, map[string]string{
		"action": "back",
		"yaml":   "- back",
		"reason": "Maestro system back — use when stuck or on wrong screen",
	})

	seen := map[string]struct{}{}
	addTap := func(el DiscoveredElement, reason string) {
		yaml := suggestTapYAML(el)
		if yaml == "" {
			return
		}
		key := yaml
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		label := el.Text
		if label == "" {
			label = el.ID
		}
		out = append(out, map[string]string{
			"action": "tapOn",
			"label":  label,
			"yaml":   "- " + strings.TrimPrefix(strings.TrimSpace(yaml), "- "),
			"reason": reason,
		})
	}

	for _, el := range elements {
		if isNavigationRecoveryElement(el) {
			addTap(el, "on-screen navigation control")
		}
	}

	if m != nil && screenKey != "" {
		for _, edge := range m.Nav {
			if edge.To != screenKey || edge.From == "" {
				continue
			}
			key := "nav:" + edge.From + "->" + edge.Step
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, map[string]string{
				"action": "navHint",
				"from":   edge.From,
				"step":   edge.Step,
				"reason": fmt.Sprintf("you reached this screen from %s via %s — try back or reverse navigation", edge.From, edge.Step),
			})
			if len(out) >= 8 {
				break
			}
		}
	}

	out = append(out, map[string]string{
		"action": "scroll",
		"yaml":   "- swipe:\n    direction: UP",
		"reason": "scroll to reveal off-screen elements",
	})

	return out
}

func stuckRecoveryMessage(streak int, screenKey string) string {
	if screenKey == "" {
		screenKey = "current screen"
	}
	return fmt.Sprintf(
		"Stuck on %q (%d read-only checks without progress). Do NOT call observe_screen or get_app_map again — use recoveryActions (tap Back/Go back or perform_step: - back), then continue the journey.",
		screenKey, streak,
	)
}

func attachScreenContext(out map[string]any, elements []DiscoveredElement, m *AppMap, screenKey string, stuck *stuckState) {
	if out == nil {
		return
	}
	recovery := buildRecoveryActions(elements, m, screenKey)
	if len(recovery) > 0 {
		out["recoveryActions"] = recovery
	}
	if stuck != nil && stuck.ReadOnlyStreak >= agentStuckReadOnlyThreshold && stuck.ScreenKey == screenKey {
		out["stuck"] = true
		out["stuckReason"] = stuckRecoveryMessage(stuck.ReadOnlyStreak, screenKey)
		out["suggestion"] = stuckRecoveryMessage(stuck.ReadOnlyStreak, screenKey)
	}
}

type stuckState struct {
	ScreenKey      string
	ReadOnlyStreak int
	FailStreak     int
	LastFailedStep string
}

func (s *Server) journalNoteReadOnlyTool(screenKey string) stuckState {
	s.agentJournal.mu.Lock()
	defer s.agentJournal.mu.Unlock()
	key := strings.TrimSpace(screenKey)
	if key == "" {
		key = strings.TrimSpace(s.agentJournal.lastScreenKey)
	}
	if key != "" && s.agentJournal.readOnlyScreen == key {
		s.agentJournal.readOnlyStreak++
	} else {
		s.agentJournal.readOnlyScreen = key
		s.agentJournal.readOnlyStreak = 1
	}
	return s.journalStuckStateLocked()
}

func (s *Server) journalNoteProgress(screenKey string) {
	s.agentJournal.mu.Lock()
	defer s.agentJournal.mu.Unlock()
	s.agentJournal.readOnlyScreen = ""
	s.agentJournal.readOnlyStreak = 0
	s.agentJournal.failScreen = ""
	s.agentJournal.failStreak = 0
	s.agentJournal.lastFailedStep = ""
	if key := strings.TrimSpace(screenKey); key != "" {
		s.agentJournal.lastScreenKey = key
	}
}

func (s *Server) journalNoteStepFailure(screenKey, stepDesc string) stuckState {
	s.agentJournal.mu.Lock()
	defer s.agentJournal.mu.Unlock()
	key := strings.TrimSpace(screenKey)
	if key == "" {
		key = strings.TrimSpace(s.agentJournal.lastScreenKey)
	}
	if key != "" && s.agentJournal.failScreen == key {
		s.agentJournal.failStreak++
	} else {
		s.agentJournal.failScreen = key
		s.agentJournal.failStreak = 1
	}
	s.agentJournal.lastFailedStep = strings.TrimSpace(stepDesc)
	return s.journalStuckStateLocked()
}

func (s *Server) journalStuckState() stuckState {
	s.agentJournal.mu.Lock()
	defer s.agentJournal.mu.Unlock()
	return s.journalStuckStateLocked()
}

func (s *Server) journalStuckStateLocked() stuckState {
	return stuckState{
		ScreenKey:      s.agentJournal.lastScreenKey,
		ReadOnlyStreak: s.agentJournal.readOnlyStreak,
		FailStreak:     s.agentJournal.failStreak,
		LastFailedStep: s.agentJournal.lastFailedStep,
	}
}
