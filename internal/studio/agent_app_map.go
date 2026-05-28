package studio

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/mohamedsoufellou/choreo/pkg/flow"
)

func (s *Server) resolveAppID(actx AgentContext) string {
	if id := strings.TrimSpace(actx.AppID); id != "" {
		return id
	}
	if actx.PlatformInfo != nil && actx.PlatformInfo.AppID != "" {
		return actx.PlatformInfo.AppID
	}
	_, info, attached := s.session.driverSnapshot()
	if attached && info != nil && info.AppID != "" {
		return info.AppID
	}
	if id := s.resolveForegroundAppID(""); id != "" {
		return id
	}
	return "unknown-app"
}

func (s *Server) loadAppMapForContext(actx AgentContext) (*AppMap, string, error) {
	appID := s.resolveAppID(actx)
	path := appMapPath(s.opts.RootDir, appID)
	if err := s.guardPath(path); err != nil {
		return nil, "", err
	}
	m, err := loadAppMap(path)
	if err != nil {
		return nil, "", err
	}
	if m == nil {
		platform := ""
		if actx.PlatformInfo != nil {
			platform = actx.PlatformInfo.Platform
		}
		m = &AppMap{
			AppID:    appID,
			Platform: platform,
			Screens:  map[string]ScreenEntry{},
			Paths:    map[string]PathEntry{},
		}
	}
	return m, path, nil
}

func (s *Server) toolGetAppProfile(actx AgentContext) (any, error) {
	appID := s.resolveAppID(actx)
	m, _, err := s.loadAppMapForContext(actx)
	if err != nil {
		return nil, err
	}
	return buildAppProfileResponse(s.opts.RootDir, appID, m), nil
}

func (s *Server) toolGetAppMap(actx AgentContext) (any, error) {
	m, path, err := s.loadAppMapForContext(actx)
	if err != nil {
		return nil, err
	}
	current := s.journalLastScreenKey()
	summary := compactAppMapSummary(m, relWorkspacePath(s.opts.RootDir, path), current)
	out := map[string]any{
		"summary":       summary,
		"appId":         m.AppID,
		"screenCount":   len(m.Screens),
		"pathCount":     len(m.Paths),
		"file":          relWorkspacePath(s.opts.RootDir, path),
		"currentScreen": current,
		"cached":        len(m.Screens) > 0,
	}
	if current != "" {
		if entry, ok := m.Screens[current]; ok {
			out["currentScreenSummary"] = compactScreenSummary(current, entry)
			out["tapSuggestions"] = buildTapSuggestions(entry.Elements, 24)
			stuck := s.journalNoteReadOnlyTool(current)
			attachScreenContext(out, entry.Elements, m, current, &stuck)
		}
	}
	if len(m.Nav) > 0 {
		nav := make([]map[string]string, 0, min(16, len(m.Nav)))
		for _, e := range m.Nav {
			nav = append(nav, map[string]string{
				"from": e.From,
				"step": e.Step,
				"to":   e.To,
			})
			if len(nav) >= 16 {
				break
			}
		}
		out["recentNav"] = nav
	}
	return out, nil
}

func relWorkspacePath(root, abs string) string {
	if rel, err := filepath.Rel(root, abs); err == nil && rel != "" && !strings.HasPrefix(rel, "..") {
		return rel
	}
	return abs
}

func (s *Server) updateAppMapFromObservation(actx AgentContext, elements []DiscoveredElement, deviceCtx map[string]any, navSource string) (screenKey string, cached bool, err error) {
	m, path, err := s.loadAppMapForContext(actx)
	if err != nil {
		return "", false, err
	}
	activity, screen := screenFromContext(deviceCtx)
	fp := screenFingerprint(elements)
	screenKey = deriveScreenKey(activity, screen, elements, m.Screens)

	prevKey := s.journalLastScreenKey()
	if navSource == "" {
		navSource = "agent"
	}
	if prevKey != "" && prevKey != screenKey {
		if lastStep := s.journalLastAction(); lastStep != "" {
			m.Nav = mergeNavEdge(m.Nav, NavEdge{From: prevKey, Step: lastStep, To: screenKey, Source: navSource})
		}
	}

	incoming := ScreenEntry{
		Fingerprint: fp,
		Activity:    activity,
		Screen:      screen,
		Elements:    elements,
	}
	if existing, ok := m.Screens[screenKey]; ok {
		m.Screens[screenKey] = mergeScreenEntry(existing, incoming)
		cached = existing.Fingerprint == fp
	} else {
		incoming.SeenCount = 1
		incoming.LastSeen = m.UpdatedAt
		m.Screens[screenKey] = incoming
	}

	if actx.PlatformInfo != nil && m.Platform == "" {
		m.Platform = actx.PlatformInfo.Platform
	}

	if err := saveAppMap(path, m); err != nil {
		return screenKey, cached, err
	}
	s.journalSetLastScreenKey(screenKey)
	return screenKey, cached, nil
}

func (s *Server) saveRecordedPathToAppMap(actx AgentContext, name string) error {
	steps := s.journalSteps()
	if len(steps) == 0 {
		return nil
	}
	yamls := make([]string, len(steps))
	for i, st := range steps {
		yamls[i] = strings.TrimPrefix(strings.TrimSpace(st.YAML), "- ")
		yamls[i] = strings.TrimSpace(yamls[i])
	}
	m, path, err := s.loadAppMapForContext(actx)
	if err != nil {
		return err
	}
	mergePathEntry(m.Paths, sanitizePathName(name), yamls)
	return saveAppMap(path, m)
}

func sanitizePathName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.TrimSuffix(name, ".yaml")
	name = strings.TrimSuffix(name, ".yml")
	return slugify(name)
}

func tryCachedScreenObserve(m *AppMap, fp, screenKey string) (map[string]any, bool) {
	if m == nil {
		return nil, false
	}
	if key, entry, ok := findScreenByFingerprint(m, fp); ok {
		return map[string]any{
			"fromCache":     true,
			"screen":        key,
			"screenSummary": compactScreenSummary(key, entry),
			"elementCount":  len(entry.Elements),
			"hint":          "Screen unchanged since last discovery. Do NOT call observe_screen again — use tapSuggestions or recoveryActions. perform_step to navigate.",
		}, true
	}
	if entry, ok := m.Screens[screenKey]; ok && entry.Fingerprint == fp {
		return map[string]any{
			"fromCache":     true,
			"screen":        screenKey,
			"screenSummary": compactScreenSummary(screenKey, entry),
			"elementCount":  len(entry.Elements),
			"hint":          "Known screen from app map. Use tapSuggestions/recoveryActions and perform_step — do not refresh with observe_screen.",
		}, true
	}
	return nil, false
}

func parseObserveForce(input json.RawMessage) bool {
	if len(input) == 0 {
		return false
	}
	var args struct {
		Force bool `json:"force"`
	}
	_ = json.Unmarshal(input, &args)
	return args.Force
}

func (s *Server) observeAppMapHint(actx AgentContext) string {
	m, path, err := s.loadAppMapForContext(actx)
	if err != nil || m == nil || len(m.Screens) == 0 {
		return ""
	}
	return fmt.Sprintf("App map: %d screens cached at %s", len(m.Screens), relWorkspacePath(s.opts.RootDir, path))
}

func appMapPromptHint(root, appID string) string {
	path := appMapPath(root, appID)
	m, err := loadAppMap(path)
	if err != nil || m == nil || len(m.Screens) == 0 {
		return ""
	}
	summary := compactAppMapSummary(m, relWorkspacePathFromRoot(root, path), "")
	if len(summary) > agentPromptMapMaxChars {
		summary = summary[:agentPromptMapMaxChars] + "\n…(truncated — use get_app_map for full map)"
	}
	return summary
}

func (s *Server) performStepHints(actx AgentContext, screenKey string, step flow.Step) []map[string]string {
	m, _, err := s.loadAppMapForContext(actx)
	if err != nil || m == nil {
		return nil
	}
	if screenKey == "" {
		screenKey = s.journalLastScreenKey()
	}
	return appMapTapHints(m, screenKey, queryFromStep(step))
}

func relWorkspacePathFromRoot(root, abs string) string {
	if rel, err := filepath.Rel(root, abs); err == nil && rel != "" && !strings.HasPrefix(rel, "..") {
		return rel
	}
	return abs
}
