package studio

import (
	"encoding/json"
	"strings"

	"gopkg.in/yaml.v3"
)

// compactYAMLForPrompt converts YAML text to minified JSON when parseable, otherwise returns truncated raw text.
func compactYAMLForPrompt(content string, maxLen int) string {
	content = strings.TrimSpace(content)
	if content == "" {
		return ""
	}
	if maxLen <= 0 {
		maxLen = agentMaxFileContext
	}

	var parsed any
	if err := yaml.Unmarshal([]byte(content), &parsed); err == nil && parsed != nil {
		if b, err := json.Marshal(parsed); err == nil {
			out := string(b)
			if len(out) > maxLen {
				return out[:maxLen] + "…(truncated)"
			}
			return out
		}
	}

	if len(content) > maxLen {
		return content[:maxLen] + "…(truncated)"
	}
	return content
}

// estimatePromptTokens approximates token count for cache threshold checks.
func estimatePromptTokens(text string) int {
	if text == "" {
		return 0
	}
	return len(text) / 4
}
