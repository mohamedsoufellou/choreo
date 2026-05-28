package studio

import (
	"regexp"
	"strconv"

	"github.com/mohamedsoufellou/choreo/pkg/flow"
)

var tapOnPointRe = regexp.MustCompile(`tapOnPoint\s*:\s*\{[^}]*x\s*:\s*(-?\d+)[^}]*y\s*:\s*(-?\d+)`)

func (s *Server) resolveStepTargetCoords(actx AgentContext, screenKey, yaml string) (intent, target string, x, y int) {
	intent, target = classifyStepIntent(yaml)
	if cx, cy := coordsFromStepYAML(yaml); cx > 0 && cy > 0 {
		return intent, target, cx, cy
	}
	step, err := flow.ParseStepsYAML(normalizeStepYAML(yaml))
	if err != nil || len(step) != 1 {
		return intent, target, 0, 0
	}
	sel := selectorFromStep(step[0])
	if sel == nil {
		return intent, target, 0, 0
	}
	m, _, err := s.loadAppMapForContext(actx)
	if err != nil || m == nil || screenKey == "" {
		return intent, target, 0, 0
	}
	el, ok := findAppMapElement(m, screenKey, *sel)
	if !ok || !el.hasCenter() {
		return intent, target, 0, 0
	}
	return intent, target, el.X, el.Y
}

func coordsFromStepYAML(yaml string) (int, int) {
	m := tapOnPointRe.FindStringSubmatch(yaml)
	if len(m) != 3 {
		return 0, 0
	}
	x, _ := strconv.Atoi(m[1])
	y, _ := strconv.Atoi(m[2])
	if x <= 0 || y <= 0 {
		return 0, 0
	}
	return x, y
}

func emitAgentIntent(emit *agentEmitter, phase, intent, target, screen string, x, y int) {
	if emit == nil {
		return
	}
	payload := map[string]any{
		"type":   "agent_intent",
		"phase":  phase,
		"intent": intent,
	}
	if target != "" {
		payload["target"] = target
	}
	if screen != "" {
		payload["screen"] = screen
	}
	if x > 0 && y > 0 {
		payload["x"] = x
		payload["y"] = y
	}
	emit.send(payload)
}

func emitStepRecorded(emit *agentEmitter, yaml, desc string, x, y int) {
	if emit == nil {
		return
	}
	payload := map[string]any{
		"type": "step_recorded",
		"yaml": yaml,
		"desc": desc,
	}
	if x > 0 && y > 0 {
		payload["x"] = x
		payload["y"] = y
	}
	emit.send(payload)
}
