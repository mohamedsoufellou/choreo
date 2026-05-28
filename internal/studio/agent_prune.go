package studio

import (
	"encoding/json"
)

// pruneAnthropicConversation keeps the tail of the transcript within limits while
// preserving assistant tool_use → user tool_result adjacency.
func pruneAnthropicConversation(msgs []anthropicMessage) []anthropicMessage {
	return pruneConversation(msgs, agentMaxAnthropicMsgs, agentMaxToolResultChars)
}

// pruneUxConversation keeps more UX explore context than the default agent chat.
func pruneUxConversation(msgs []anthropicMessage) []anthropicMessage {
	return pruneConversation(msgs, uxMaxAnthropicMsgs, uxMaxToolResultChars)
}

const (
	uxMaxAnthropicMsgs   = 36
	uxMaxToolResultChars = 8192
)

func pruneConversation(msgs []anthropicMessage, maxMsgs, maxToolChars int) []anthropicMessage {
	if len(msgs) == 0 {
		return msgs
	}
	msgs = truncateOldToolResultsWithLimit(msgs, maxToolChars)
	if len(msgs) <= maxMsgs {
		return msgs
	}

	start := len(msgs) - maxMsgs
	for start < len(msgs) && isToolResultMessage(msgs[start]) {
		start++
	}
	if start >= len(msgs) {
		start = len(msgs) - 1
		if start < 0 {
			start = 0
		}
	}
	out := append([]anthropicMessage(nil), msgs[start:]...)
	return truncateOldToolResultsWithLimit(out, maxToolChars)
}

func truncateOldToolResults(msgs []anthropicMessage) []anthropicMessage {
	return truncateOldToolResultsWithLimit(msgs, agentMaxToolResultChars)
}

func truncateOldToolResultsWithLimit(msgs []anthropicMessage, maxToolChars int) []anthropicMessage {
	if len(msgs) == 0 {
		return msgs
	}
	lastUser := -1
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == "user" {
			lastUser = i
			break
		}
	}
	out := make([]anthropicMessage, len(msgs))
	copy(out, msgs)
	for i := range out {
		if out[i].Role != "user" || i == lastUser {
			continue
		}
		out[i].Content = shrinkToolResultContentWithLimit(out[i].Content, maxToolChars)
	}
	return out
}

func isToolResultMessage(msg anthropicMessage) bool {
	switch c := msg.Content.(type) {
	case []map[string]any:
		return len(c) > 0 && c[0]["type"] == "tool_result"
	case []any:
		if len(c) == 0 {
			return false
		}
		if m, ok := c[0].(map[string]any); ok {
			return m["type"] == "tool_result"
		}
	}
	return false
}

func shrinkToolResultContent(content any) any {
	return shrinkToolResultContentWithLimit(content, agentMaxToolResultChars)
}

func shrinkToolResultContentWithLimit(content any, maxChars int) any {
	switch c := content.(type) {
	case []map[string]any:
		out := make([]map[string]any, len(c))
		for i, block := range c {
			out[i] = shrinkToolResultBlockWithLimit(block, maxChars)
		}
		return out
	case []any:
		out := make([]any, len(c))
		for i, item := range c {
			if m, ok := item.(map[string]any); ok {
				out[i] = shrinkToolResultBlockWithLimit(m, maxChars)
			} else {
				out[i] = item
			}
		}
		return out
	case string:
		return shrinkToolResultTextWithLimit(c, maxChars)
	default:
		return content
	}
}

func shrinkToolResultBlock(block map[string]any) map[string]any {
	return shrinkToolResultBlockWithLimit(block, agentMaxToolResultChars)
}

func shrinkToolResultBlockWithLimit(block map[string]any, maxChars int) map[string]any {
	if block["type"] != "tool_result" {
		return block
	}
	out := make(map[string]any, len(block))
	for k, v := range block {
		out[k] = v
	}
	switch content := block["content"].(type) {
	case string:
		out["content"] = shrinkToolResultTextWithLimit(content, maxChars)
	case []map[string]any:
		trimmed := make([]map[string]any, 0, len(content))
		for _, b := range content {
			if b["type"] == "text" {
				if s, ok := b["text"].(string); ok {
					trimmed = append(trimmed, map[string]any{"type": "text", "text": shrinkToolResultTextWithLimit(s, maxChars)})
					continue
				}
			}
			trimmed = append(trimmed, b)
		}
		out["content"] = trimmed
	}
	return out
}

func shrinkToolResultText(text string) string {
	return shrinkToolResultTextWithLimit(text, agentMaxToolResultChars)
}

func shrinkToolResultTextWithLimit(text string, maxChars int) string {
	if len(text) <= maxChars {
		return text
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(text), &m); err == nil {
		m["truncated"] = true
		m["hint"] = "Re-call get_app_map or read_flow for full data"
		if b, err := json.Marshal(m); err == nil && len(b) <= maxChars {
			return string(b)
		}
	}
	return text[:maxChars] + "…(truncated — re-call get_app_map or read_flow)"
}
