package studio

import (
	"encoding/json"
	"fmt"
	"strings"
)

func uxToolStatusMessage(name string, input any) string {
	switch name {
	case "observe_screen":
		return "Looking at the screen…"
	case "perform_step":
		if m, ok := input.(map[string]any); ok {
			if yaml, _ := m["yaml"].(string); yaml != "" {
				return friendlyStepDescription(yaml)
			}
		}
		return "Trying the next action…"
	case "get_app_map":
		return "Loading what we already know about this app…"
	case "get_app_profile":
		return "Reading app notes…"
	case "get_device_context":
		return "Checking device…"
	case "get_ui_tree":
		return "Reading the screen layout…"
	case "record_finding":
		return "Saving a note about this screen…"
	case "ask_user":
		return "Need your help for a moment…"
	case "finish_exploration":
		return "Wrapping up the test…"
	default:
		return ""
	}
}

func friendlyStepDescription(yaml string) string {
	yaml = strings.TrimSpace(yaml)
	yaml = strings.TrimPrefix(yaml, "- ")
	lower := strings.ToLower(yaml)
	switch {
	case strings.HasPrefix(lower, "tapon:"), strings.HasPrefix(lower, "tapon "):
		target := extractYAMLValue(yaml)
		if target != "" {
			return fmt.Sprintf("Tapping “%s”…", target)
		}
		return "Tapping a button…"
	case strings.HasPrefix(lower, "scroll"):
		return "Scrolling the screen…"
	case strings.HasPrefix(lower, "back"):
		return "Going back…"
	case strings.HasPrefix(lower, "inputtext:"):
		return "Typing text…"
	case strings.HasPrefix(lower, "swipe"):
		return "Swiping…"
	case strings.HasPrefix(lower, "launchapp"):
		return "Opening the app…"
	default:
		if len(yaml) > 48 {
			yaml = yaml[:48] + "…"
		}
		return fmt.Sprintf("Doing: %s", yaml)
	}
}

func extractYAMLValue(yaml string) string {
	if i := strings.Index(yaml, ":"); i >= 0 {
		v := strings.TrimSpace(yaml[i+1:])
		v = strings.Trim(v, `"'`)
		return v
	}
	return ""
}

func (s *Server) emitUxScreenTips(emit *agentEmitter, result any) {
	m, ok := result.(map[string]any)
	if !ok || emit == nil {
		return
	}

	screen, _ := m["screen"].(string)
	// Note: m["screenSummary"] / m["summary"] are LLM-context blobs (raw element
	// dumps). They must NEVER be shown to users — keep tips human-readable.

	tips := make([]string, 0, 6)
	if screen != "" {
		header := fmt.Sprintf("On %s", humanizeScreenKey(screen))
		if count, ok := elementCount(m); ok {
			header = fmt.Sprintf("%s · %d elements", header, count)
		}
		tips = append(tips, header)
	}

	appendTapTips(&tips, m["tapSuggestions"])

	if stuck, _ := m["stuck"].(bool); stuck {
		tips = append(tips, "The bot may be stuck — try back navigation or a different button.")
		appendRecoveryTips(&tips, m["recoveryActions"])
	}

	if len(tips) == 0 {
		return
	}

	emit.send(map[string]any{
		"type":   "ux_tips",
		"screen": screen,
		"tips":   tips,
	})
}

func elementCount(m map[string]any) (int, bool) {
	switch v := m["elementCount"].(type) {
	case int:
		return v, true
	case int64:
		return int(v), true
	case float64:
		return int(v), true
	}
	return 0, false
}

func appendTapTips(tips *[]string, raw any) {
	items, ok := raw.([]any)
	if !ok {
		if typed, ok := raw.([]map[string]string); ok {
			for i, item := range typed {
				if i >= 5 {
					break
				}
				label := firstNonEmpty(item["label"], item["id"])
				if label != "" {
					*tips = append(*tips, fmt.Sprintf("Try tapping: %s", label))
				}
			}
			return
		}
		return
	}
	for i, item := range items {
		if i >= 5 {
			break
		}
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		label := firstNonEmpty(
			stringField(m, "label"),
			stringField(m, "text"),
			stringField(m, "id"),
		)
		if label != "" {
			*tips = append(*tips, fmt.Sprintf("Try tapping: %s", label))
		}
	}
}

func appendRecoveryTips(tips *[]string, raw any) {
	items, ok := raw.([]any)
	if !ok {
		return
	}
	for i, item := range items {
		if i >= 3 {
			break
		}
		if s, ok := item.(string); ok && s != "" {
			*tips = append(*tips, "Recovery idea: "+s)
		}
	}
}

func humanizeScreenKey(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return "unknown screen"
	}
	key = strings.ReplaceAll(key, "_", " ")
	key = strings.ReplaceAll(key, "-", " ")
	return key
}

func (s *Server) emitUxPerformTips(emit *agentEmitter, result any) {
	m, ok := result.(map[string]any)
	if !ok || emit == nil {
		return
	}
	tips := make([]string, 0, 4)
	if errMsg, _ := m["error"].(string); errMsg != "" {
		tips = append(tips, "That action failed: "+errMsg)
	}
	if stuck, _ := m["stuck"].(bool); stuck {
		tips = append(tips, "Looks stuck on this screen — the bot will try something else.")
		appendRecoveryTips(&tips, m["recoveryActions"])
	}
	appendTapTips(&tips, m["tapHints"])
	if len(tips) == 0 {
		return
	}
	emit.send(map[string]any{
		"type": "ux_tips",
		"tips": tips,
	})
}

func uxToolInputYAML(input json.RawMessage) string {
	var args struct {
		YAML string `json:"yaml"`
	}
	_ = json.Unmarshal(input, &args)
	return args.YAML
}
