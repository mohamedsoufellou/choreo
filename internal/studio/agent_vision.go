package studio

import "strings"

// modelSupportsVision reports whether the configured LLM can accept image/screenshot input.
func modelSupportsVision(provider, model string) bool {
	switch strings.TrimSpace(provider) {
	case providerAnthropic:
		return true
	case providerOpenRouter:
		return openRouterModelSupportsVision(model)
	default:
		return false
	}
}

func openRouterModelSupportsVision(model string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	if m == "" {
		return false
	}
	// OpenRouter DeepSeek V4 family is text-in only on listed endpoints.
	if strings.Contains(m, "deepseek/deepseek-v4") {
		return false
	}
	// Conservative default for OpenRouter — avoid 404 "No endpoints found that support image input".
	return strings.Contains(m, "vision") ||
		strings.Contains(m, "gemini") ||
		strings.Contains(m, "gpt-4o") ||
		strings.Contains(m, "claude")
}

func stripAllVisionFromMessages(msgs []anthropicMessage) []anthropicMessage {
	if len(msgs) == 0 {
		return msgs
	}
	out := make([]anthropicMessage, len(msgs))
	for i, msg := range msgs {
		out[i] = anthropicMessage{Role: msg.Role}
		if msg.Role == "user" {
			out[i].Content = stripImagesFromContent(msg.Content)
		} else {
			out[i].Content = msg.Content
		}
	}
	return out
}

func isOpenRouterImageInputError(body string) bool {
	lower := strings.ToLower(body)
	return strings.Contains(lower, "image input") ||
		strings.Contains(lower, "no endpoints found") ||
		strings.Contains(lower, "multimodal")
}

func stripImageURLsFromOpenAIMessages(msgs []openAIMessage) []openAIMessage {
	out := make([]openAIMessage, len(msgs))
	for i, msg := range msgs {
		out[i] = openAIMessage{
			Role:       msg.Role,
			ToolCallID: msg.ToolCallID,
			ToolCalls:  msg.ToolCalls,
			Content:    stripImageURLsFromOpenAIContent(msg.Content),
		}
	}
	return out
}

func stripImageURLsFromOpenAIContent(content any) any {
	switch c := content.(type) {
	case string:
		return c
	case []map[string]any:
		return stripImageURLParts(c)
	case []any:
		parts := make([]any, 0, len(c))
		for _, item := range c {
			if m, ok := item.(map[string]any); ok {
				if m["type"] == "image_url" {
					parts = append(parts, map[string]any{
						"type": "text",
						"text": "[screenshot omitted — text-only model]",
					})
					continue
				}
				parts = append(parts, m)
			}
		}
		if len(parts) == 1 {
			if text, ok := parts[0].(map[string]any)["text"].(string); ok {
				return text
			}
		}
		return parts
	default:
		return content
	}
}

func stripImageURLParts(parts []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(parts))
	for _, part := range parts {
		if part["type"] == "image_url" {
			out = append(out, map[string]any{
				"type": "text",
				"text": "[screenshot omitted — text-only model]",
			})
			continue
		}
		out = append(out, part)
	}
	if len(out) == 0 {
		return []map[string]any{{"type": "text", "text": "[screenshot omitted — text-only model]"}}
	}
	return out
}

func openAIMessagesContainImages(msgs []openAIMessage) bool {
	for _, msg := range msgs {
		switch c := msg.Content.(type) {
		case []map[string]any:
			for _, part := range c {
				if part["type"] == "image_url" {
					return true
				}
			}
		case []any:
			for _, item := range c {
				if m, ok := item.(map[string]any); ok && m["type"] == "image_url" {
					return true
				}
			}
		}
	}
	return false
}

func buildToolResultMessageWithVision(toolUseID, toolName string, outcome agentToolOutcome, visionEnabled bool) map[string]any {
	if !visionEnabled {
		outcome.Images = nil
	}
	return buildToolResultMessage(toolUseID, toolName, outcome)
}
