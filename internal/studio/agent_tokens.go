package studio

import (
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	agentVisionMaxWidth        = 320
	agentVisionJPEGQuality     = 55
	agentMaxScreenshots        = 2
	defaultUxMaxScreenshots    = 8
	agentMaxToolHierarchy      = 2048
	agentPromptMapMaxChars     = 600
	agentPromptProfileMaxChars = 800
)

func uxMaxScreenshots() int {
	v := strings.TrimSpace(os.Getenv("CHOREO_UX_MAX_SCREENSHOTS"))
	if v == "" {
		return defaultUxMaxScreenshots
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return defaultUxMaxScreenshots
	}
	if n > 24 {
		return 24
	}
	return n
}

func (s *Server) journalScreenshotAllowed() bool {
	s.agentJournal.mu.Lock()
	defer s.agentJournal.mu.Unlock()
	limit := agentMaxScreenshots
	s.uxExploreMu.Lock()
	if s.uxExploreActive {
		limit = uxMaxScreenshots()
		if s.uxExploreTurbo || s.agentChatTurbo {
			if limit > 2 {
				limit = 2
			}
		}
	}
	s.uxExploreMu.Unlock()
	return s.agentJournal.screenshotCount < limit
}

func (s *Server) journalRecordScreenshot() {
	s.agentJournal.mu.Lock()
	defer s.agentJournal.mu.Unlock()
	s.agentJournal.screenshotCount++
}

func (s *Server) journalScreenshotCount() int {
	s.agentJournal.mu.Lock()
	defer s.agentJournal.mu.Unlock()
	return s.agentJournal.screenshotCount
}

// trimToolResultForAPI reduces token-heavy fields before sending to Anthropic.
func trimToolResultForAPI(toolName string, result any) any {
	m, ok := result.(map[string]any)
	if !ok {
		return result
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	switch toolName {
	case "observe_screen":
		delete(out, "hierarchy")
		// `elements` was added for the server-side critic — fold it into the
		// existing token-efficient screenSummary before sending to the LLM.
		if summary, ok := out["screenSummary"].(string); ok && summary != "" {
			out["elements"] = summary
			delete(out, "screenSummary")
		} else {
			delete(out, "elements")
		}
		compactPlanner(out)
	case "perform_step":
		// Critic-only fields are useful internally but cheap to compress for the LLM.
		compactPlanner(out)
		if v, ok := out["verification"].(map[string]any); ok {
			out["verification"] = compactVerification(v)
		}
	case "get_app_map":
		if summary, ok := out["summary"].(string); ok && len(summary) > agentPromptMapMaxChars {
			out["summary"] = summary[:agentPromptMapMaxChars] + "\n…(truncated)"
		}
		// keep currentScreenSummary + tapSuggestions intact
	case "get_ui_tree":
		if tree, ok := out["tree"].(string); ok && len(tree) > agentMaxToolHierarchy {
			out["tree"] = tree[:agentMaxToolHierarchy] + "\n…(truncated)"
		}
	}
	return out
}

// compactPlanner shrinks the planner.* payload before it's sent to the LLM.
// Goal: keep the model informed about coverage without ballooning prompt size.
func compactPlanner(out map[string]any) {
	p, ok := out["planner"].(plannerStatus)
	if !ok {
		return
	}
	if len(p.VisitedScreens) > 12 {
		p.VisitedScreens = p.VisitedScreens[:12]
	}
	if len(p.UnvisitedTargets) > 3 {
		p.UnvisitedTargets = p.UnvisitedTargets[:3]
	}
	for i := range p.UnvisitedTargets {
		if len(p.UnvisitedTargets[i].Elements) > 3 {
			p.UnvisitedTargets[i].Elements = p.UnvisitedTargets[i].Elements[:3]
		}
	}
	if len(p.Pathways) > 3 {
		p.Pathways = p.Pathways[:3]
	}
	out["planner"] = p
}

func compactVerification(v map[string]any) map[string]any {
	if v == nil {
		return v
	}
	keep := map[string]bool{
		"status": true, "note": true, "screenChanged": true,
		"prevScreen": true, "postScreen": true, "intent": true, "target": true,
	}
	out := make(map[string]any, len(keep))
	for k := range v {
		if keep[k] {
			out[k] = v[k]
		}
	}
	return out
}

func stripStaleVisionFromMessages(msgs []anthropicMessage) []anthropicMessage {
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
		out[i].Content = stripImagesFromContent(out[i].Content)
	}
	return out
}

func stripImagesFromContent(content any) any {
	switch c := content.(type) {
	case []map[string]any:
		return stripImagesFromToolResults(c)
	case []any:
		out := make([]any, len(c))
		for i, item := range c {
			if m, ok := item.(map[string]any); ok {
				out[i] = stripImagesFromSingleToolResult(m)
			} else {
				out[i] = item
			}
		}
		return out
	default:
		return content
	}
}

func stripImagesFromToolResults(results []map[string]any) []map[string]any {
	out := make([]map[string]any, len(results))
	for i, r := range results {
		out[i] = stripImagesFromSingleToolResult(r)
	}
	return out
}

func stripImagesFromSingleToolResult(r map[string]any) map[string]any {
	content := r["content"]
	switch c := content.(type) {
	case []map[string]any:
		r["content"] = replaceImagesInBlocks(c)
	case []any:
		blocks := make([]map[string]any, 0, len(c))
		for _, item := range c {
			if m, ok := item.(map[string]any); ok {
				blocks = append(blocks, m)
			}
		}
		r["content"] = replaceImagesInBlocks(blocks)
	}
	return r
}

func replaceImagesInBlocks(blocks []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(blocks))
	for _, b := range blocks {
		if b["type"] == "image" {
			out = append(out, map[string]any{
				"type": "text",
				"text": "[screenshot omitted from history to save tokens]",
			})
			continue
		}
		out = append(out, b)
	}
	return out
}

func isRateLimitError(status int, body string) bool {
	if status == http.StatusTooManyRequests {
		return true
	}
	return status == http.StatusBadRequest && strings.Contains(body, "rate_limit")
}

func retryDelayFromResponse(resp *http.Response, attempt int) time.Duration {
	if resp != nil {
		if v := resp.Header.Get("Retry-After"); v != "" {
			if secs, err := strconv.Atoi(v); err == nil && secs > 0 {
				return time.Duration(secs) * time.Second
			}
		}
	}
	// default backoff: 15s, 30s, 45s
	return time.Duration(15*(attempt+1)) * time.Second
}

func friendlyOpenRouterError(status int, body string) string {
	lower := strings.ToLower(body)
	if status == http.StatusPaymentRequired ||
		strings.Contains(lower, "insufficient_quota") ||
		strings.Contains(lower, "out of credits") {
		return "OpenRouter credits required for the selected model. " +
			"In Settings → Model, choose \"DeepSeek V4 Flash (free)\" (deepseek/deepseek-v4-flash:free), " +
			"or add credits at https://openrouter.ai/settings/credits"
	}
	if strings.Contains(lower, "image input") || strings.Contains(lower, "no endpoints found") {
		return "The selected OpenRouter model does not support screenshots (text-only). " +
			"DeepSeek V4 Flash is text-only — the agent now skips images automatically. Retry, or pick a vision model in Settings."
	}
	if isRateLimitError(status, body) {
		return friendlyProviderRateLimitError(providerOpenRouter, body)
	}
	return fmt.Sprintf("OpenRouter API error: %s", strings.TrimSpace(body))
}

func friendlyProviderRateLimitError(provider, body string) string {
	if strings.Contains(body, "rate_limit") || strings.Contains(strings.ToLower(body), "rate limit") {
		switch provider {
		case providerOpenRouter:
			return "OpenRouter rate limit reached. Wait ~60 seconds and try again, or use a shorter request."
		default:
			return "Anthropic rate limit reached (too many input tokens per minute). " +
				"The agent now uses fewer tokens — wait ~60 seconds and try again, or use a shorter request."
		}
	}
	label := provider
	if label == "" {
		label = "LLM"
	}
	return fmt.Sprintf("%s API error: %s", label, strings.TrimSpace(body))
}
