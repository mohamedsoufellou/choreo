package studio

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type anthropicMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type anthropicRequestBody struct {
	Model     string             `json:"model"`
	MaxTokens int                `json:"max_tokens"`
	System    any                `json:"system"`
	Messages  []anthropicMessage `json:"messages"`
	Tools     []map[string]any   `json:"tools,omitempty"`
	Stream    bool               `json:"stream"`
}

type contentBlock struct {
	Type  string          `json:"type"`
	Text  string          `json:"text,omitempty"`
	ID    string          `json:"id,omitempty"`
	Name  string          `json:"name,omitempty"`
	Input json.RawMessage `json:"input,omitempty"`
}

type streamState struct {
	blocks     []contentBlock
	stopReason string
	usage      anthropicUsage
}

type anthropicMessageResponse struct {
	Content    []anthropicContentBlock `json:"content"`
	StopReason string                  `json:"stop_reason"`
	Usage      anthropicUsage          `json:"usage"`
}

type anthropicUsage struct {
	InputTokens              int `json:"input_tokens"`
	OutputTokens             int `json:"output_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens"`
}

type anthropicContentBlock struct {
	Type  string          `json:"type"`
	Text  string          `json:"text,omitempty"`
	ID    string          `json:"id,omitempty"`
	Name  string          `json:"name,omitempty"`
	Input json.RawMessage `json:"input,omitempty"`
}

func (s *Server) runAnthropicAgentLoop(r *http.Request, apiKey, model, provider string, req AgentChatRequest, emit *agentEmitter) error {
	system := buildAgentSystemBlocks(req.Context)
	if req.Turbo {
		system = appendAgentTurboNote(system)
	}
	messages := trimAgentMessages(toAnthropicMessages(req.Messages))
	tools := agentToolDefinitions()
	maxTokens := agentMaxTokensForTurbo(req.Turbo)

	for iter := 0; iter < agentMaxIterations(); iter++ {
		emit.send(map[string]any{
			"type":    "status",
			"phase":   "thinking",
			"message": fmt.Sprintf("Thinking… (step %d)", iter+1),
		})

		messages = stripStaleVisionFromMessages(messages)
		messages = pruneAnthropicConversation(messages)

		body, err := json.Marshal(anthropicRequestBody{
			Model:     model,
			MaxTokens: maxTokens,
			System:    system,
			Messages:  messages,
			Tools:     tools,
			Stream:    false,
		})
		if err != nil {
			return err
		}

		var respBody []byte
		var upResp *http.Response
		requestStarted := time.Now()
		for attempt := 0; attempt < 4; attempt++ {
			upReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, anthropicMessagesURL, bytes.NewReader(body))
			if err != nil {
				return err
			}
			upReq.Header.Set("Content-Type", "application/json")
			upReq.Header.Set("x-api-key", apiKey)
			upReq.Header.Set("anthropic-version", anthropicVersion)
			if agentPromptCacheEnabled() {
				upReq.Header.Set("anthropic-beta", anthropicBetaPromptCache)
			}

			client := &http.Client{Timeout: 10 * time.Minute}
			upResp, err = client.Do(upReq)
			if err != nil {
				return err
			}

			respBody, err = io.ReadAll(io.LimitReader(upResp.Body, 8*1024*1024))
			upResp.Body.Close()
			if err != nil {
				return err
			}

			if upResp.StatusCode == http.StatusOK {
				break
			}
			if isRateLimitError(upResp.StatusCode, string(respBody)) && attempt < 3 {
				delay := retryDelayFromResponse(upResp, attempt)
				emit.send(map[string]any{
					"type":    "status",
					"phase":   "waiting",
					"message": fmt.Sprintf("Rate limited — retrying in %ds…", int(delay.Seconds())),
				})
				select {
				case <-r.Context().Done():
					return r.Context().Err()
				case <-time.After(delay):
				}
				continue
			}
			return fmt.Errorf("%s", friendlyProviderRateLimitError(providerAnthropic, string(respBody)))
		}

		state, err := parseAnthropicMessage(respBody, emit)
		if err != nil {
			return err
		}
		step := s.recordAgentLLMStep(iter+1, provider, model, state.usage, nil, time.Since(requestStarted))
		emitLLMUsage(emit, step, s.currentAgentUsageTotals())

		if len(state.blocks) == 0 {
			return nil
		}

		assistantContent := buildAssistantContent(state)
		messages = append(messages, anthropicMessage{Role: "assistant", Content: assistantContent})

		if state.stopReason != "tool_use" {
			emit.send(map[string]any{"type": "status", "phase": "done", "message": "Done"})
			return nil
		}

		toolResults, err := s.executeAgentToolBlocks(r, req, emit, state.blocks, true)
		if err != nil {
			return err
		}
		if len(toolResults) == 0 {
			return nil
		}

		messages = append(messages, anthropicMessage{Role: "user", Content: toolResults})
	}

	return fmt.Errorf("%s", agentMaxIterationsError())
}

func emitCacheUsage(emit *agentEmitter, usage anthropicUsage) {
	if usage.CacheReadInputTokens == 0 && usage.CacheCreationInputTokens == 0 {
		return
	}
	emit.send(map[string]any{
		"type":                     "cache_usage",
		"inputTokens":              usage.InputTokens,
		"outputTokens":             usage.OutputTokens,
		"cacheReadInputTokens":     usage.CacheReadInputTokens,
		"cacheCreationInputTokens": usage.CacheCreationInputTokens,
	})
}

func shouldSkipEmptyWriteTool(block contentBlock) bool {
	if block.Name != "write_flow" && block.Name != "create_flow" && block.Name != "submit_flow_spec" {
		return false
	}
	m, err := parseToolInputMap(block.Input)
	if err != nil {
		return false
	}
	switch block.Name {
	case "submit_flow_spec":
		name := stringField(m, "name", "flow", "title")
		steps, hasSteps := m["steps"].([]any)
		launch, _ := m["launchApp"].(bool)
		return name == "" || (!launch && (!hasSteps || len(steps) == 0))
	case "create_flow":
		return stringField(m, "name", "flow", "title") == "" || stringField(m, "content", "yaml", "body", "text") == ""
	}
	path := stringField(m, "path", "file", "filepath", "flow", "flow_path", "filename")
	content := stringField(m, "content", "yaml", "body", "text")
	return path == "" && content == ""
}

func toAnthropicMessages(msgs []AgentMessage) []anthropicMessage {
	out := make([]anthropicMessage, len(msgs))
	for i, m := range msgs {
		out[i] = anthropicMessage{Role: m.Role, Content: m.Content}
	}
	return out
}

func trimAgentMessages(msgs []anthropicMessage) []anthropicMessage {
	if len(msgs) <= agentMaxHistoryMsgs {
		return msgs
	}
	return msgs[len(msgs)-agentMaxHistoryMsgs:]
}

func parseAnthropicMessage(body []byte, emit *agentEmitter) (*streamState, error) {
	var resp anthropicMessageResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parse anthropic response: %w", err)
	}

	state := &streamState{stopReason: resp.StopReason, usage: resp.Usage}
	for _, b := range resp.Content {
		switch b.Type {
		case "text":
			if b.Text != "" {
				emit.send(map[string]any{"type": "text", "text": b.Text})
				state.blocks = append(state.blocks, contentBlock{Type: "text", Text: b.Text})
			}
		case "tool_use":
			input := b.Input
			if len(input) == 0 {
				input = json.RawMessage("{}")
			}
			state.blocks = append(state.blocks, contentBlock{
				Type:  "tool_use",
				ID:    b.ID,
				Name:  b.Name,
				Input: input,
			})
		}
	}
	return state, nil
}

func buildAssistantContent(state *streamState) any {
	var blocks []any
	for _, b := range state.blocks {
		switch b.Type {
		case "text":
			if b.Text != "" {
				blocks = append(blocks, map[string]any{"type": "text", "text": b.Text})
			}
		case "tool_use":
			blocks = append(blocks, map[string]any{
				"type":  "tool_use",
				"id":    b.ID,
				"name":  b.Name,
				"input": normalizeToolInput(b.Input),
			})
		}
	}
	if len(blocks) == 0 {
		return ""
	}
	if len(blocks) == 1 {
		if textBlock, ok := blocks[0].(map[string]any); ok && textBlock["type"] == "text" {
			return textBlock["text"]
		}
	}
	return blocks
}

// normalizeToolInput parses tool input for Anthropic message replay (must be an object).
func normalizeToolInput(raw json.RawMessage) map[string]any {
	out := map[string]any{}
	if len(raw) == 0 {
		return out
	}
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return map[string]any{}
	}
	return out
}

func buildToolResultMessage(toolUseID, toolName string, outcome agentToolOutcome) map[string]any {
	trimmed := trimToolResultForAPI(toolName, outcome.Result)
	text := toolResultContent(trimmed)
	if len(outcome.Images) == 0 {
		return map[string]any{
			"type":        "tool_result",
			"tool_use_id": toolUseID,
			"content":     text,
		}
	}

	blocks := []map[string]any{
		{"type": "text", "text": text},
	}
	for _, img := range outcome.Images {
		blocks = append(blocks, map[string]any{
			"type": "image",
			"source": map[string]any{
				"type":       "base64",
				"media_type": img.MediaType,
				"data":       img.Data,
			},
		})
	}
	return map[string]any{
		"type":        "tool_result",
		"tool_use_id": toolUseID,
		"content":     blocks,
	}
}
