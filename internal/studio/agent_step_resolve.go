package studio

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/mohamedsoufellou/choreo/pkg/core"
	"github.com/mohamedsoufellou/choreo/pkg/flow"
)

const defaultAgentExploreStepTimeoutMs = 30000

func agentExploreStepTimeoutMs() int {
	raw := strings.TrimSpace(os.Getenv("CHOREO_AGENT_STEP_TIMEOUT_MS"))
	if raw == "" {
		return defaultAgentExploreStepTimeoutMs
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1000 {
		return defaultAgentExploreStepTimeoutMs
	}
	if n > 120000 {
		return 120000
	}
	return n
}

func withAgentDriverContext(driver core.Driver, fn func() error) error {
	if d, ok := driver.(interface{ SetContext(context.Context) }); ok {
		d.SetContext(context.Background())
	}
	return fn()
}

func ensureAgentExploreTimeout(step flow.Step) flow.Step {
	return ensureAgentExploreTimeoutMs(step, agentExploreStepTimeoutMs())
}

func (s *Server) ensureAgentExploreTimeout(step flow.Step) flow.Step {
	timeout := agentExploreStepTimeoutMs()
	s.uxExploreMu.Lock()
	turbo := s.uxExploreTurbo || s.agentChatTurbo
	s.uxExploreMu.Unlock()
	if turbo && timeout > 10000 {
		timeout = 10000
	}
	return ensureAgentExploreTimeoutMs(step, timeout)
}

func ensureAgentExploreTimeoutMs(step flow.Step, timeout int) flow.Step {
	switch s := step.(type) {
	case *flow.TapOnStep:
		if s.TimeoutMs < timeout {
			copy := *s
			copy.TimeoutMs = timeout
			return &copy
		}
	case *flow.DoubleTapOnStep:
		if s.TimeoutMs < timeout {
			copy := *s
			copy.TimeoutMs = timeout
			return &copy
		}
	case *flow.LongPressOnStep:
		if s.TimeoutMs < timeout {
			copy := *s
			copy.TimeoutMs = timeout
			return &copy
		}
	case *flow.InputTextStep:
		if s.TimeoutMs < timeout {
			copy := *s
			copy.TimeoutMs = timeout
			return &copy
		}
	case *flow.ScrollUntilVisibleStep:
		if s.TimeoutMs < timeout {
			copy := *s
			copy.TimeoutMs = timeout
			return &copy
		}
	}
	return step
}

func (s *Server) resolveAgentExploreStep(actx AgentContext, screenKey string, step flow.Step) (flow.Step, string, bool) {
	m, _, err := s.loadAppMapForContext(actx)
	if err != nil || m == nil || screenKey == "" {
		return step, "", false
	}
	sel := selectorFromStep(step)
	if sel == nil {
		return step, "", false
	}
	el, ok := findAppMapElement(m, screenKey, *sel)
	if !ok {
		return step, "", false
	}
	resolved := applyDiscoveredElementToStep(step, el)
	desc := fmt.Sprintf("resolved via app map: %s", suggestTapYAML(el))
	return resolved, desc, true
}

func selectorFromStep(step flow.Step) *flow.Selector {
	switch s := step.(type) {
	case *flow.TapOnStep:
		return &s.Selector
	case *flow.DoubleTapOnStep:
		return &s.Selector
	case *flow.LongPressOnStep:
		return &s.Selector
	default:
		return nil
	}
}

func findAppMapElement(m *AppMap, screenKey string, sel flow.Selector) (DiscoveredElement, bool) {
	if m == nil || screenKey == "" {
		return DiscoveredElement{}, false
	}
	entry, ok := m.Screens[screenKey]
	if !ok {
		return DiscoveredElement{}, false
	}
	wantText := strings.TrimSpace(sel.Text)
	wantID := strings.TrimSpace(sel.ID)

	for _, el := range entry.Elements {
		if wantID != "" && el.ID != "" && strings.EqualFold(el.ID, wantID) {
			return el, true
		}
		if wantText != "" && el.Text != "" && strings.EqualFold(strings.TrimSpace(el.Text), wantText) {
			return el, true
		}
	}
	// Common agent mistake: using visible label as id.
	for _, el := range entry.Elements {
		if wantID != "" && el.Text != "" && strings.EqualFold(strings.TrimSpace(el.Text), wantID) {
			return el, true
		}
	}
	for _, el := range entry.Elements {
		if wantText == "" {
			continue
		}
		if el.Text != "" && fuzzyTextMatch(el.Text, wantText) {
			return el, true
		}
	}
	return DiscoveredElement{}, false
}

func fuzzyTextMatch(have, want string) bool {
	h := strings.ToLower(strings.TrimSpace(have))
	w := strings.ToLower(strings.TrimSpace(want))
	if h == w {
		return true
	}
	return strings.Contains(h, w) || strings.Contains(w, h)
}

func applyDiscoveredElementToStep(step flow.Step, el DiscoveredElement) flow.Step {
	switch s := step.(type) {
	case *flow.TapOnStep:
		copy := *s
		copy.Selector = selectorForElement(el)
		return &copy
	case *flow.DoubleTapOnStep:
		copy := *s
		copy.Selector = selectorForElement(el)
		return &copy
	case *flow.LongPressOnStep:
		copy := *s
		copy.Selector = selectorForElement(el)
		return &copy
	default:
		return step
	}
}

func selectorForElement(el DiscoveredElement) flow.Selector {
	sel := flow.Selector{}
	if strings.TrimSpace(el.ID) != "" {
		sel.ID = strings.TrimSpace(el.ID)
	}
	if strings.TrimSpace(el.Text) != "" {
		sel.Text = strings.TrimSpace(el.Text)
	}
	return sel
}

func suggestTapYAML(el DiscoveredElement) string {
	if el.ID != "" && el.Text != "" {
		return fmt.Sprintf("tapOn: {id: %q, text: %q}", el.ID, el.Text)
	}
	if el.Text != "" {
		return fmt.Sprintf("tapOn: %q", el.Text)
	}
	if el.ID != "" {
		return fmt.Sprintf("tapOn: {id: %q}", el.ID)
	}
	return ""
}

func buildTapSuggestions(elements []DiscoveredElement, limit int) []map[string]string {
	if limit <= 0 {
		limit = 24
	}
	elements = prioritizeInteractiveElements(elements)
	out := make([]map[string]string, 0, min(limit, len(elements)))
	for _, el := range elements {
		yaml := suggestTapYAML(el)
		if yaml == "" {
			continue
		}
		label := el.Text
		if label == "" {
			label = el.ID
		}
		entry := map[string]string{
			"label": label,
			"id":    el.ID,
			"role":  el.Role,
			"yaml":  yaml,
		}
		if el.hasCenter() {
			entry["x"] = fmt.Sprintf("%d", el.X)
			entry["y"] = fmt.Sprintf("%d", el.Y)
		}
		out = append(out, entry)
		if len(out) >= limit {
			break
		}
	}
	return out
}

func appMapTapHints(m *AppMap, screenKey, query string) []map[string]string {
	if m == nil || screenKey == "" {
		return nil
	}
	entry, ok := m.Screens[screenKey]
	if !ok {
		return nil
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return buildTapSuggestions(entry.Elements, 12)
	}
	var matches []DiscoveredElement
	for _, el := range entry.Elements {
		if el.Text != "" && fuzzyTextMatch(el.Text, query) {
			matches = append(matches, el)
		} else if el.ID != "" && fuzzyTextMatch(el.ID, query) {
			matches = append(matches, el)
		}
	}
	return buildTapSuggestions(matches, 8)
}

func queryFromStep(step flow.Step) string {
	sel := selectorFromStep(step)
	if sel == nil {
		return ""
	}
	if strings.TrimSpace(sel.Text) != "" {
		return strings.TrimSpace(sel.Text)
	}
	return strings.TrimSpace(sel.ID)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func friendlyPerformStepError(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if strings.Contains(msg, "context canceled") {
		return msg + " (device step interrupted — retry perform_step; avoid stopping the agent mid-step)"
	}
	return msg
}
