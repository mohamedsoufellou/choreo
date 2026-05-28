package studio

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

func (s *Server) runUxAgentLoop(r *http.Request, apiKey, model, provider string, session *uxSessionState, actx AgentContext, emit *agentEmitter) error {
	systemPrompt := buildUxSystemPrompt(session, actx) + agentTextOnlySystemNote(provider, model)
	initial := uxInitialUserMessage(session)
	messages := []anthropicMessage{{Role: "user", Content: initial}}
	vision := provider != providerAnthropic && openRouterModelSupportsVision(model)
	if provider == providerAnthropic {
		vision = true
	}

	for iter := 0; iter < agentMaxIterations(); iter++ {
		if session.isFinished() {
			return nil
		}

		if steer := drainUxSteerMessages(); len(steer) > 0 {
			for _, msg := range steer {
				messages = append(messages, anthropicMessage{
					Role:    "user",
					Content: fmt.Sprintf("User steering note (follow this): %s", msg),
				})
				emit.send(map[string]any{
					"type":    "status",
					"phase":   "steer",
					"message": msg,
				})
			}
		}

		emit.send(map[string]any{
			"type":    "status",
			"phase":   "thinking",
			"message": fmt.Sprintf("Planning next move (%d)…", iter+1),
		})

		stopHeartbeat := s.startUxHeartbeat(r.Context(), emit)
		var state *streamState
		var err error

		if provider == providerOpenRouter {
			if vision {
				messages = stripStaleVisionFromMessages(messages)
			} else {
				messages = stripAllVisionFromMessages(messages)
			}
			messages = pruneUxConversation(messages)
			openAIMessages := anthropicMessagesToOpenAI(systemPrompt, messages, vision)
			if !vision {
				openAIMessages = stripImageURLsFromOpenAIMessages(openAIMessages)
			}
			body := openAIRequestBody{
				Model:     model,
				MaxTokens: uxAgentMaxTokensForSession(session),
				Messages:  openAIMessages,
				Tools:     uxToolDefinitionsOpenAI(),
			}
			state, err = callOpenRouterChat(r, apiKey, body, emit)
		} else {
			messages = stripStaleVisionFromMessages(messages)
			messages = pruneUxConversation(messages)
			anthropicTools := uxToolDefinitions()
			maxTokens := uxAgentMaxTokensForSession(session)
			if session.isTurbo() && agentStreamEnabled() {
				state, err = s.callAnthropicUxChatStream(r, apiKey, model, systemPrompt, messages, anthropicTools, maxTokens, emit)
			} else {
				state, err = s.callAnthropicUxChat(r, apiKey, model, systemPrompt, messages, anthropicTools, maxTokens, emit)
			}
		}
		stopHeartbeat()
		if err != nil {
			return err
		}
		if state == nil || len(state.blocks) == 0 {
			return nil
		}

		messages = append(messages, anthropicMessage{Role: "assistant", Content: buildAssistantContent(state)})

		if state.stopReason != "tool_use" {
			emit.send(map[string]any{"type": "status", "phase": "done", "message": "Exploration paused"})
			return nil
		}

		finished, toolResults, err := s.executeUxToolBlocks(r, session, actx, emit, state.blocks, vision, provider, model, apiKey)
		if err != nil {
			return err
		}
		if finished || session.isFinished() {
			emit.send(map[string]any{"type": "status", "phase": "done", "message": "Exploration complete"})
			return nil
		}
		// Smart auto-finish: when the planner declares saturation and the model
		// has not voluntarily called finish_exploration after 2 nudges, end the
		// session ourselves to save tokens and respect the user's time.
		if shouldAutoFinish(session, s, actx) {
			if _, _, err := s.toolUxFinishExploration(r, session, actx, emit, provider, model, apiKey, nil); err == nil {
				emit.send(map[string]any{"type": "status", "phase": "done", "message": "Exploration auto-finished — coverage saturated"})
				return nil
			}
		}
		if len(toolResults) == 0 {
			return nil
		}
		messages = append(messages, anthropicMessage{Role: "user", Content: toolResults})
	}

	return fmt.Errorf("%s", agentMaxIterationsError())
}

// shouldAutoFinish is the safety net for the saturation logic in ux_planner.
// We only auto-finish when (a) the planner says we're saturated AND (b) the
// model has been nudged at least twice but kept exploring anyway. This keeps
// the human-facing test from running forever and saves tokens.
func shouldAutoFinish(session *uxSessionState, s *Server, actx AgentContext) bool {
	if session == nil || session.isDeepReview() {
		return false
	}
	appMap, _, _ := s.loadAppMapForContext(actx)
	current := s.journalLastScreenKey()
	status := computePlannerStatus(session, appMap, current)
	if !status.Saturated {
		return false
	}
	session.mu.Lock()
	streak := session.noNewScreenStreak
	turbo := session.turbo || session.mode == UxModeTurbo
	session.mu.Unlock()
	limit := 8
	if turbo {
		limit = 5
	}
	return streak >= limit
}

func (s *Server) startUxHeartbeat(ctx context.Context, emit *agentEmitter) func() {
	if emit == nil {
		return func() {}
	}
	done := make(chan struct{})
	// Faster cadence (1.2s) and richer copy so it never feels stuck.
	earlyMessages := []string{
		"Reading the screen…",
		"Mapping out options…",
		"Picking the best next action…",
	}
	laterMessages := []string{
		"Still planning — the screen has a lot going on…",
		"Considering the most user-like move…",
		"Almost there…",
	}
	go func() {
		start := time.Now()
		ticker := time.NewTicker(1200 * time.Millisecond)
		defer ticker.Stop()
		i := 0
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				elapsed := time.Since(start)
				var msg string
				if elapsed < 6*time.Second {
					msg = earlyMessages[i%len(earlyMessages)]
				} else {
					msg = laterMessages[i%len(laterMessages)]
				}
				emit.send(map[string]any{
					"type":    "status",
					"phase":   "thinking",
					"message": msg,
				})
				i++
			}
		}
	}()
	return func() { close(done) }
}

func (s *Server) callAnthropicUxChat(r *http.Request, apiKey, model, system string, messages []anthropicMessage, tools []map[string]any, maxTokens int, emit *agentEmitter) (*streamState, error) {
	if maxTokens <= 0 {
		maxTokens = uxAgentMaxTokens
	}
	body, err := json.Marshal(anthropicRequestBody{
		Model:     model,
		MaxTokens: maxTokens,
		System:    system,
		Messages:  messages,
		Tools:     tools,
		Stream:    false,
	})
	if err != nil {
		return nil, err
	}
	respBody, err := anthropicHTTPPost(r, apiKey, body)
	if err != nil {
		return nil, err
	}
	return parseAnthropicMessage(respBody, emit)
}

func anthropicHTTPPost(r *http.Request, apiKey string, body []byte) ([]byte, error) {
	upReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, anthropicMessagesURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	upReq.Header.Set("Content-Type", "application/json")
	upReq.Header.Set("x-api-key", apiKey)
	upReq.Header.Set("anthropic-version", anthropicVersion)

	client := &http.Client{Timeout: 10 * time.Minute}
	upResp, err := client.Do(upReq)
	if err != nil {
		return nil, err
	}
	defer upResp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(upResp.Body, 8*1024*1024))
	if err != nil {
		return nil, err
	}
	if upResp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("anthropic API error: %s", strings.TrimSpace(string(respBody)))
	}
	return respBody, nil
}

func (s *Server) callAnthropicUxChatStream(r *http.Request, apiKey, model, system string, messages []anthropicMessage, tools []map[string]any, maxTokens int, emit *agentEmitter) (*streamState, error) {
	if maxTokens <= 0 {
		maxTokens = uxAgentMaxTokens
	}
	body, err := json.Marshal(anthropicRequestBody{
		Model:     model,
		MaxTokens: maxTokens,
		System:    system,
		Messages:  messages,
		Tools:     tools,
		Stream:    true,
	})
	if err != nil {
		return nil, err
	}
	upReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, anthropicMessagesURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	upReq.Header.Set("Content-Type", "application/json")
	upReq.Header.Set("x-api-key", apiKey)
	upReq.Header.Set("anthropic-version", anthropicVersion)
	upReq.Header.Set("Accept", "text/event-stream")

	client := &http.Client{Timeout: 10 * time.Minute}
	upResp, err := client.Do(upReq)
	if err != nil {
		return nil, err
	}
	defer upResp.Body.Close()
	if upResp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(upResp.Body, 64*1024))
		return nil, fmt.Errorf("anthropic API error: %s", strings.TrimSpace(string(raw)))
	}
	return parseAnthropicSSE(upResp.Body, emit)
}

func parseAnthropicSSE(r io.Reader, emit *agentEmitter) (*streamState, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	state := &streamState{}
	var currentEvent string
	toolInputs := map[int]*strings.Builder{}
	toolMeta := map[int]contentBlock{}

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "event: ") {
			currentEvent = strings.TrimPrefix(line, "event: ")
			continue
		}
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")
		if data == "[DONE]" {
			break
		}
		switch currentEvent {
		case "content_block_start":
			var ev struct {
				Index        int          `json:"index"`
				ContentBlock contentBlock `json:"content_block"`
			}
			if json.Unmarshal([]byte(data), &ev) == nil {
				block := ev.ContentBlock
				block.Type = ev.ContentBlock.Type
				if block.Type == "tool_use" {
					toolMeta[ev.Index] = block
					toolInputs[ev.Index] = &strings.Builder{}
				} else if block.Type == "text" {
					state.blocks = append(state.blocks, block)
				}
			}
		case "content_block_delta":
			var ev struct {
				Index int `json:"index"`
				Delta struct {
					Type        string `json:"type"`
					Text        string `json:"text"`
					PartialJSON string `json:"partial_json"`
				} `json:"delta"`
			}
			if json.Unmarshal([]byte(data), &ev) != nil {
				continue
			}
			if ev.Delta.Type == "text_delta" && ev.Delta.Text != "" {
				if emit != nil {
					emit.send(map[string]any{"type": "text", "text": ev.Delta.Text})
				}
				if len(state.blocks) > 0 && state.blocks[len(state.blocks)-1].Type == "text" {
					state.blocks[len(state.blocks)-1].Text += ev.Delta.Text
				} else {
					state.blocks = append(state.blocks, contentBlock{Type: "text", Text: ev.Delta.Text})
				}
			}
			if ev.Delta.Type == "input_json_delta" && ev.Delta.PartialJSON != "" {
				if b, ok := toolInputs[ev.Index]; ok {
					b.WriteString(ev.Delta.PartialJSON)
				}
			}
		case "message_delta":
			var ev struct {
				Delta struct {
					StopReason string `json:"stop_reason"`
				} `json:"delta"`
			}
			if json.Unmarshal([]byte(data), &ev) == nil && ev.Delta.StopReason != "" {
				state.stopReason = ev.Delta.StopReason
			}
		}
	}
	for idx, meta := range toolMeta {
		inputStr := ""
		if b, ok := toolInputs[idx]; ok {
			inputStr = b.String()
		}
		state.blocks = append(state.blocks, contentBlock{
			Type:  "tool_use",
			ID:    meta.ID,
			Name:  meta.Name,
			Input: json.RawMessage(inputStr),
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if state.stopReason == "" {
		state.stopReason = "end_turn"
	}
	return state, nil
}
