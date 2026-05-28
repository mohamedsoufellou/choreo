package studio

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const openRouterChatURL = "https://openrouter.ai/api/v1/chat/completions"

type openAIRequestBody struct {
	Model     string           `json:"model"`
	MaxTokens int              `json:"max_tokens"`
	Messages  []openAIMessage  `json:"messages"`
	Tools     []map[string]any `json:"tools,omitempty"`
	Stream    bool             `json:"stream"`
}

type openAIMessage struct {
	Role       string           `json:"role"`
	Content    any              `json:"content,omitempty"`
	ToolCalls  []openAIToolCall `json:"tool_calls,omitempty"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
}

type openAIToolCall struct {
	ID       string             `json:"id"`
	Type     string             `json:"type"`
	Function openAIFunctionCall `json:"function"`
}

type openAIFunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type openAIChatResponse struct {
	Choices []struct {
		Message      openAIMessage `json:"message"`
		FinishReason string        `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int     `json:"prompt_tokens"`
		CompletionTokens int     `json:"completion_tokens"`
		TotalCost        float64 `json:"total_cost,omitempty"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func (s *Server) runOpenRouterAgentLoop(r *http.Request, apiKey, model, provider string, req AgentChatRequest, emit *agentEmitter) error {
	systemPrompt := buildAgentSystemPrompt(req.Context) + agentTextOnlySystemNote(provider, model)
	if req.Turbo {
		systemPrompt += buildAgentTurboSystemNote()
	}
	messages := trimAgentMessages(toAnthropicMessages(req.Messages))
	tools := agentToolDefinitionsOpenAI()
	vision := openRouterModelSupportsVision(model)
	maxTokens := agentMaxTokensForTurbo(req.Turbo)

	for iter := 0; iter < agentMaxIterations(); iter++ {
		emit.send(map[string]any{
			"type":    "status",
			"phase":   "thinking",
			"message": fmt.Sprintf("Thinking… (step %d)", iter+1),
		})

		if vision {
			messages = stripStaleVisionFromMessages(messages)
		} else {
			messages = stripAllVisionFromMessages(messages)
		}
		messages = pruneAnthropicConversation(messages)

		openAIMessages := anthropicMessagesToOpenAI(systemPrompt, messages, vision)
		if !vision {
			openAIMessages = stripImageURLsFromOpenAIMessages(openAIMessages)
		}
		body := openAIRequestBody{
			Model:     model,
			MaxTokens: maxTokens,
			Messages:  openAIMessages,
			Tools:     tools,
		}

		requestStarted := time.Now()
		var state *streamState
		var err error
		for attempt := 0; attempt < 4; attempt++ {
			state, err = callOpenRouterChat(r, apiKey, body, emit)
			if err == nil {
				break
			}
			if isOpenRouterImageInputError(err.Error()) && openAIMessagesContainImages(openAIMessages) {
				openAIMessages = stripImageURLsFromOpenAIMessages(openAIMessages)
				body.Messages = openAIMessages
				emit.send(map[string]any{
					"type":    "status",
					"phase":   "waiting",
					"message": "Stripped screenshots for text-only model — retrying…",
				})
				continue
			}
			errMsg := err.Error()
			if attempt < 3 && strings.Contains(strings.ToLower(errMsg), "rate") {
				delay := time.Duration(attempt+1) * 15 * time.Second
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
			return err
		}
		if err != nil {
			return err
		}

		step := s.recordAgentLLMStep(iter+1, provider, model, state.usage, nil, time.Since(requestStarted))
		emitLLMUsage(emit, step, s.currentAgentUsageTotals())

		if len(state.blocks) == 0 {
			return nil
		}

		messages = append(messages, anthropicMessage{Role: "assistant", Content: buildAssistantContent(state)})

		if state.stopReason != "tool_use" {
			emit.send(map[string]any{"type": "status", "phase": "done", "message": "Done"})
			return nil
		}

		toolResults, err := s.executeAgentToolBlocks(r, req, emit, state.blocks, vision)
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

func agentToolDefinitionsOpenAI() []map[string]any {
	anthropicTools := agentToolDefinitions()
	out := make([]map[string]any, 0, len(anthropicTools))
	for _, tool := range anthropicTools {
		fn := map[string]any{
			"name":        tool["name"],
			"description": tool["description"],
		}
		if schema, ok := tool["input_schema"]; ok {
			fn["parameters"] = schema
		}
		out = append(out, map[string]any{
			"type":     "function",
			"function": fn,
		})
	}
	return out
}

func anthropicMessagesToOpenAI(systemPrompt string, msgs []anthropicMessage, includeImages bool) []openAIMessage {
	out := make([]openAIMessage, 0, len(msgs)+1)
	if strings.TrimSpace(systemPrompt) != "" {
		out = append(out, openAIMessage{Role: "system", Content: systemPrompt})
	}
	for _, msg := range msgs {
		out = append(out, expandAnthropicMessage(msg, includeImages)...)
	}
	return out
}

func expandAnthropicMessage(msg anthropicMessage, includeImages bool) []openAIMessage {
	switch content := msg.Content.(type) {
	case string:
		if strings.TrimSpace(content) == "" {
			return nil
		}
		return []openAIMessage{{Role: msg.Role, Content: content}}
	case []map[string]any:
		return expandAnthropicBlocks(msg.Role, content, includeImages)
	case []any:
		blocks := make([]map[string]any, 0, len(content))
		for _, item := range content {
			if m, ok := item.(map[string]any); ok {
				blocks = append(blocks, m)
			}
		}
		return expandAnthropicBlocks(msg.Role, blocks, includeImages)
	default:
		if msg.Content == nil {
			return nil
		}
		return []openAIMessage{{Role: msg.Role, Content: fmt.Sprint(msg.Content)}}
	}
}

func expandAnthropicBlocks(role string, blocks []map[string]any, includeImages bool) []openAIMessage {
	if len(blocks) == 0 {
		return nil
	}

	if role == "assistant" {
		var textParts []string
		var toolCalls []openAIToolCall
		for _, block := range blocks {
			switch block["type"] {
			case "text":
				if text, ok := block["text"].(string); ok && text != "" {
					textParts = append(textParts, text)
				}
			case "tool_use":
				id, _ := block["id"].(string)
				name, _ := block["name"].(string)
				args, _ := json.Marshal(block["input"])
				if len(args) == 0 {
					args = []byte("{}")
				}
				toolCalls = append(toolCalls, openAIToolCall{
					ID:   id,
					Type: "function",
					Function: openAIFunctionCall{
						Name:      name,
						Arguments: string(args),
					},
				})
			}
		}
		msg := openAIMessage{Role: "assistant"}
		if len(textParts) > 0 {
			msg.Content = strings.Join(textParts, "\n")
		}
		if len(toolCalls) > 0 {
			msg.ToolCalls = toolCalls
		}
		if msg.Content == nil && len(msg.ToolCalls) == 0 {
			return nil
		}
		return []openAIMessage{msg}
	}

	if role == "user" && blocks[0]["type"] == "tool_result" {
		out := make([]openAIMessage, 0, len(blocks))
		for _, block := range blocks {
			toolUseID, _ := block["tool_use_id"].(string)
			out = append(out, openAIMessage{
				Role:       "tool",
				ToolCallID: toolUseID,
				Content:    openAIToolResultContent(block["content"], includeImages),
			})
		}
		return out
	}

	parts := anthropicBlocksToOpenAIContent(blocks, includeImages)
	if len(parts) == 0 {
		return nil
	}
	if len(parts) == 1 {
		if text, ok := parts[0]["text"].(string); ok {
			return []openAIMessage{{Role: role, Content: text}}
		}
	}
	return []openAIMessage{{Role: role, Content: parts}}
}

func anthropicBlocksToOpenAIContent(blocks []map[string]any, includeImages bool) []map[string]any {
	out := make([]map[string]any, 0, len(blocks))
	for _, block := range blocks {
		switch block["type"] {
		case "text":
			if text, ok := block["text"].(string); ok && text != "" {
				out = append(out, map[string]any{"type": "text", "text": text})
			}
		case "image":
			if !includeImages {
				out = append(out, map[string]any{
					"type": "text",
					"text": "[screenshot omitted — text-only model]",
				})
				continue
			}
			if source, ok := block["source"].(map[string]any); ok {
				mediaType, _ := source["media_type"].(string)
				data, _ := source["data"].(string)
				if data != "" {
					if mediaType == "" {
						mediaType = "image/jpeg"
					}
					out = append(out, map[string]any{
						"type": "image_url",
						"image_url": map[string]any{
							"url": fmt.Sprintf("data:%s;base64,%s", mediaType, data),
						},
					})
				}
			}
		}
	}
	return out
}

func openAIToolResultContent(content any, includeImages bool) any {
	switch c := content.(type) {
	case string:
		return c
	case []map[string]any:
		parts := anthropicBlocksToOpenAIContent(c, includeImages)
		if len(parts) == 1 {
			if text, ok := parts[0]["text"].(string); ok {
				return text
			}
		}
		if len(parts) > 0 {
			return parts
		}
		return ""
	case []any:
		blocks := make([]map[string]any, 0, len(c))
		for _, item := range c {
			if m, ok := item.(map[string]any); ok {
				blocks = append(blocks, m)
			}
		}
		return openAIToolResultContent(blocks, includeImages)
	default:
		if content == nil {
			return ""
		}
		return fmt.Sprint(content)
	}
}

func parseOpenRouterMessage(body []byte, emit *agentEmitter) (*streamState, error) {
	var resp openAIChatResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parse openrouter response: %w", err)
	}
	if resp.Error != nil && resp.Error.Message != "" {
		return nil, fmt.Errorf("%s", friendlyOpenRouterError(0, string(body)))
	}
	if len(resp.Choices) == 0 {
		return nil, fmt.Errorf("openrouter API returned no choices")
	}

	choice := resp.Choices[0]
	state := &streamState{
		usage: anthropicUsage{
			InputTokens:  resp.Usage.PromptTokens,
			OutputTokens: resp.Usage.CompletionTokens,
		},
	}
	switch choice.FinishReason {
	case "tool_calls":
		state.stopReason = "tool_use"
	default:
		state.stopReason = choice.FinishReason
	}

	if text, ok := choice.Message.Content.(string); ok && strings.TrimSpace(text) != "" {
		if emit != nil {
			emit.send(map[string]any{"type": "text", "text": text})
		}
		state.blocks = append(state.blocks, contentBlock{Type: "text", Text: text})
	}

	for _, call := range choice.Message.ToolCalls {
		args := json.RawMessage(call.Function.Arguments)
		if len(args) == 0 {
			args = json.RawMessage("{}")
		}
		state.blocks = append(state.blocks, contentBlock{
			Type:  "tool_use",
			ID:    call.ID,
			Name:  call.Function.Name,
			Input: args,
		})
	}

	return state, nil
}

func (s *Server) executeAgentToolBlocks(r *http.Request, req AgentChatRequest, emit *agentEmitter, blocks []contentBlock, visionEnabled bool) ([]map[string]any, error) {
	toolCount := 0
	for _, block := range blocks {
		if block.Type == "tool_use" {
			toolCount++
		}
	}
	if toolCount == 0 {
		return nil, nil
	}

	emit.send(map[string]any{
		"type":    "status",
		"phase":   "tools",
		"message": fmt.Sprintf("Running %d action(s)…", toolCount),
	})

	var toolResults []map[string]any
	for _, block := range blocks {
		if block.Type != "tool_use" {
			continue
		}
		if shouldSkipEmptyWriteTool(block) {
			toolResults = append(toolResults, map[string]any{
				"type":        "tool_result",
				"tool_use_id": block.ID,
				"content":     `{"error":"tool input was empty — use submit_flow_spec, create_flow, or write_flow with required fields"}`,
			})
			emit.send(map[string]any{
				"type":   "tool_result",
				"name":   block.Name,
				"result": map[string]string{"error": "tool input was empty"},
			})
			continue
		}
		outcome := s.executeAgentTool(r.Context(), block.Name, block.Input, req.Context, emit)
		toolResults = append(toolResults, buildToolResultMessageWithVision(block.ID, block.Name, outcome, visionEnabled))
	}
	return toolResults, nil
}
