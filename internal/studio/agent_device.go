package studio

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	"strings"

	"github.com/mohamedsoufellou/choreo/pkg/core"
	"github.com/mohamedsoufellou/choreo/pkg/flow"
	"github.com/mohamedsoufellou/choreo/pkg/mirror"
)

var errExploreBudgetExceeded = errors.New("exploration step budget exceeded")

var allowedExploreSteps = map[flow.StepType]bool{
	flow.StepLaunchApp:             true,
	flow.StepTapOn:                 true,
	flow.StepTapOnPoint:            true,
	flow.StepInputText:             true,
	flow.StepSwipe:                 true,
	flow.StepScroll:                true,
	flow.StepBack:                  true,
	flow.StepPressKey:              true,
	flow.StepHideKeyboard:          true,
	flow.StepAssertVisible:         true,
	flow.StepWaitForAnimationToEnd: true,
}

func (s *Server) toolObserveScreen(input json.RawMessage, actx AgentContext) (any, []agentImageBlock, error) {
	driver, _, attached := s.session.driverSnapshot()
	if !attached || driver == nil {
		return nil, nil, fmt.Errorf("no device attached")
	}

	force := parseObserveForce(input)

	elements := []DiscoveredElement{}
	var hierarchyActivity, hierarchyScreen string
	if raw, err := driver.Hierarchy(); err == nil {
		elements, hierarchyActivity, hierarchyScreen = parseHierarchy(raw)
	}

	deviceCtx, _ := s.toolGetDeviceContext(actx)
	deviceMap, _ := deviceCtx.(map[string]any)
	deviceMap = mergeDeviceScreenContext(deviceMap, hierarchyActivity, hierarchyScreen)

	activity, screen := screenFromContext(deviceMap)
	fp := screenFingerprint(elements)
	m, _, _ := s.loadAppMapForContext(actx)
	screenKey := deriveScreenKey(activity, screen, elements, nil)
	_, knownBefore := m.Screens[screenKey]

	if !force {
		if cached, ok := tryCachedScreenObserve(m, fp, screenKey); ok {
			screenKey, _, err := s.updateAppMapFromObservation(actx, elements, deviceMap, "agent")
			if err != nil {
				return nil, nil, err
			}
			cached["screen"] = screenKey
			cached["fingerprint"] = fp
			cached["elements"] = elements
			stuck := s.journalNoteReadOnlyTool(screenKey)
			cached["tapSuggestions"] = buildTapSuggestions(elements, 24)
			attachScreenContext(cached, elements, m, screenKey, &stuck)
			return cached, nil, nil
		}
	}

	screenKey, _, err := s.updateAppMapFromObservation(actx, elements, deviceMap, "agent")
	if err != nil {
		return nil, nil, err
	}

	screenSummary := compactScreenSummary(screenKey, ScreenEntry{Elements: elements})
	includeScreenshot := s.agentVisionEnabled() && s.journalScreenshotAllowed() && (force || !knownBefore)

	if !includeScreenshot {
		out := map[string]any{
			"fromCache":         !force && knownBefore,
			"screen":            screenKey,
			"fingerprint":       fp,
			"elements":          elements,
			"summary":           fmt.Sprintf("Screen %s (%d elements). No screenshot — use get_app_map or element list.", screenKey, len(elements)),
			"elementCount":      len(elements),
			"screenSummary":     screenSummary,
			"screenshotSkipped": true,
			"tapSuggestions":    buildTapSuggestions(elements, 24),
		}
		if !s.agentVisionEnabled() {
			out["visionDisabled"] = true
			out["summary"] = fmt.Sprintf("Screen %s (%d elements). Model is text-only — use get_app_map / screenSummary for selectors.", screenKey, len(elements))
		}
		if deviceMap != nil {
			out["device"] = deviceMap
		}
		stuck := s.journalNoteReadOnlyTool(screenKey)
		attachScreenContext(out, elements, m, screenKey, &stuck)
		return out, nil, nil
	}

	raw, err := driver.Screenshot()
	if err != nil || len(raw) == 0 {
		return nil, nil, fmt.Errorf("screenshot failed: %w", err)
	}

	jpeg, err := mirror.EncodeScreenFrame(raw, agentVisionMaxWidth, agentVisionJPEGQuality)
	if err != nil {
		return nil, nil, fmt.Errorf("encode screenshot: %w", err)
	}
	s.journalRecordScreenshot()

	width, height := screenshotDimensions(jpeg)

	out := map[string]any{
		"fromCache":      false,
		"screen":         screenKey,
		"fingerprint":    fp,
		"elements":       elements,
		"summary":        fmt.Sprintf("Screen captured (%dx%d). %d interactive elements.", width, height, len(elements)),
		"width":          width,
		"height":         height,
		"elementCount":   len(elements),
		"screenSummary":  screenSummary,
		"tapSuggestions": buildTapSuggestions(elements, 24),
	}
	if deviceMap != nil {
		out["device"] = deviceMap
	}
	if remaining := agentMaxScreenshots - s.journalScreenshotCount(); remaining >= 0 {
		out["screenshotsRemaining"] = remaining
	}
	stuck := s.journalNoteReadOnlyTool(screenKey)
	attachScreenContext(out, elements, m, screenKey, &stuck)

	images := []agentImageBlock{{
		MediaType: "image/jpeg",
		Data:      base64.StdEncoding.EncodeToString(jpeg),
	}}
	return out, images, nil
}

func screenshotDimensions(jpeg []byte) (int, int) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(jpeg))
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}

func (s *Server) toolPerformStep(input json.RawMessage, emit *agentEmitter, actx AgentContext) (any, error) {
	driver, _, attached := s.session.driverSnapshot()
	if !attached || driver == nil {
		return nil, fmt.Errorf("no device attached")
	}

	var args struct {
		YAML string `json:"yaml"`
	}
	if err := json.Unmarshal(input, &args); err != nil {
		return nil, err
	}
	yaml := strings.TrimSpace(args.YAML)
	if yaml == "" {
		return nil, fmt.Errorf("yaml is required (e.g. - tapOn: \"Login\")")
	}

	steps, err := flow.ParseStepsYAML(yaml)
	if err != nil {
		return nil, err
	}
	if len(steps) != 1 {
		return nil, fmt.Errorf("perform_step accepts exactly one step, got %d", len(steps))
	}

	step := steps[0]
	if !allowedExploreSteps[step.Type()] {
		return nil, fmt.Errorf("step type %q is not allowed during exploration", step.Type())
	}

	screenKey := s.journalLastScreenKey()
	var resolvedNote string
	if resolved, note, ok := s.resolveAgentExploreStep(actx, screenKey, step); ok {
		step = resolved
		resolvedNote = note
	}
	step = s.ensureAgentExploreTimeout(step)

	count, err := s.journalIncrementExplore()
	if err != nil {
		return nil, err
	}

	normalizedYAML := stepToJournalYAML(step)
	s.journalSetLastAction(step.Describe())

	var result *core.CommandResult
	var execErr error
	if err := withAgentDriverContext(driver, func() error {
		result, execErr = s.executeOnDriver(driver, step)
		return execErr
	}); err != nil {
		stuck := s.journalNoteStepFailure(screenKey, step.Describe())
		out := map[string]any{
			"success":     false,
			"error":       friendlyPerformStepError(err),
			"step":        step.Describe(),
			"exploreStep": count,
		}
		if resolvedNote != "" {
			out["selectorNote"] = resolvedNote
		}
		if hints := s.performStepHints(actx, screenKey, step); len(hints) > 0 {
			out["tapHints"] = hints
			out["hint"] = "Use tapHints yaml values — do not use visible labels as id"
		}
		m, _, _ := s.loadAppMapForContext(actx)
		key := screenKey
		if key == "" {
			key = s.journalLastScreenKey()
		}
		var elements []DiscoveredElement
		if m != nil && key != "" {
			if entry, ok := m.Screens[key]; ok {
				elements = entry.Elements
			}
		}
		attachScreenContext(out, elements, m, key, &stuck)
		if stuck.FailStreak >= agentStuckReadOnlyThreshold {
			out["stuck"] = true
			out["suggestion"] = fmt.Sprintf(
				"%d failed step(s) on this screen — try recoveryActions (Back/Go back or - back) before retrying the same tap.",
				stuck.FailStreak,
			)
		}
		return out, nil
	}

	s.journalNoteProgress(s.journalLastScreenKey())
	s.journalRecord(normalizedYAML, step.Describe())
	if !s.isUxExploreActive() {
		emit.send(map[string]any{
			"type": "step_recorded",
			"yaml": normalizedYAML,
			"desc": step.Describe(),
		})
	}

	out := map[string]any{
		"success":     true,
		"message":     result.Message,
		"step":        step.Describe(),
		"yaml":        normalizedYAML,
		"exploreStep": count,
	}
	if resolvedNote != "" {
		out["selectorNote"] = resolvedNote
	}
	return out, nil
}

func stepToJournalYAML(step flow.Step) string {
	desc := strings.TrimSpace(step.Describe())
	if desc == "" {
		return ""
	}
	// Describe() returns "tapOn: ..." — normalize to flow step line.
	if strings.HasPrefix(desc, "- ") {
		return desc
	}
	return "- " + desc
}

func (s *Server) toolGetRecordedSteps(actx AgentContext) (any, error) {
	steps := s.journalSteps()
	yamls := make([]string, len(steps))
	descs := make([]string, len(steps))
	for i, st := range steps {
		yamls[i] = st.YAML
		descs[i] = st.Desc
	}
	count := len(steps)
	suggestion := "No steps recorded yet — use perform_step on the device to build the journey."
	if count > 0 {
		suggestion = fmt.Sprintf(
			"%d step(s) recorded; confirm lastScreen and lastAction match the user's requested end state (see userTask) before submit_flow_spec.",
			count,
		)
	}
	out := map[string]any{
		"count":         count,
		"recordedCount": count,
		"steps":         steps,
		"yamls":         yamls,
		"descs":         descs,
		"lastScreen":    s.journalLastScreenKey(),
		"lastAction":    s.journalLastAction(),
		"suggestion":    suggestion,
	}
	if task := strings.TrimSpace(actx.CurrentTask); task != "" {
		out["userTask"] = task
	}
	return out, nil
}

func normalizeStepYAML(yaml string) string {
	yaml = strings.TrimSpace(yaml)
	if !strings.HasPrefix(yaml, "-") {
		yaml = "- " + yaml
	}
	return yaml
}
