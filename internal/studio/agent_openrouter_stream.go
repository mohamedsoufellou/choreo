package studio

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
)

func agentStreamEnabled() bool {
	v := strings.TrimSpace(os.Getenv("CHOREO_AGENT_STREAM"))
	if v == "" {
		return true
	}
	switch strings.ToLower(v) {
	case "0", "false", "no", "off":
		return false
	default:
		return true
	}
}

type openAIStreamChunk struct {
	Choices []struct {
		Delta struct {
			Content   string `json:"content"`
			ToolCalls []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Type     string `json:"type"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens     int     `json:"prompt_tokens"`
		CompletionTokens int     `json:"completion_tokens"`
		TotalCost        float64 `json:"total_cost"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

type accumulatingToolCall struct {
	id        string
	name      string
	arguments strings.Builder
}

func callOpenRouterChat(r *http.Request, apiKey string, body openAIRequestBody, emit *agentEmitter) (*streamState, error) {
	if !agentStreamEnabled() {
		return callOpenRouterChatBuffered(r, apiKey, body, emit)
	}
	body.Stream = true
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	upReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, openRouterChatURL, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	upReq.Header.Set("Content-Type", "application/json")
	upReq.Header.Set("Authorization", "Bearer "+apiKey)
	upReq.Header.Set("HTTP-Referer", "https://github.com/Gitupdatessl/choreo")
	upReq.Header.Set("X-Title", "Choreo Studio")
	upReq.Header.Set("Accept", "text/event-stream")

	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Do(upReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		return nil, fmt.Errorf("%s", friendlyOpenRouterError(resp.StatusCode, string(raw)))
	}

	return parseOpenRouterSSE(resp.Body, emit)
}

func callOpenRouterChatBuffered(r *http.Request, apiKey string, body openAIRequestBody, emit *agentEmitter) (*streamState, error) {
	body.Stream = false
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	upReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, openRouterChatURL, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	upReq.Header.Set("Content-Type", "application/json")
	upReq.Header.Set("Authorization", "Bearer "+apiKey)
	upReq.Header.Set("HTTP-Referer", "https://github.com/Gitupdatessl/choreo")
	upReq.Header.Set("X-Title", "Choreo Studio")

	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Do(upReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s", friendlyOpenRouterError(resp.StatusCode, string(raw)))
	}
	return parseOpenRouterMessage(raw, emit)
}

func parseOpenRouterSSE(r io.Reader, emit *agentEmitter) (*streamState, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)

	var textBuilder strings.Builder
	toolCalls := map[int]*accumulatingToolCall{}
	state := &streamState{}
	finishReason := ""

	flushText := func(delta string) {
		if delta == "" {
			return
		}
		textBuilder.WriteString(delta)
		if emit != nil {
			emit.send(map[string]any{"type": "text", "text": delta})
		}
	}

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")
		if data == "[DONE]" {
			break
		}

		var chunk openAIStreamChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}
		if chunk.Error != nil && chunk.Error.Message != "" {
			return nil, fmt.Errorf("%s", chunk.Error.Message)
		}
		if chunk.Usage != nil {
			state.usage.InputTokens = chunk.Usage.PromptTokens
			state.usage.OutputTokens = chunk.Usage.CompletionTokens
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		choice := chunk.Choices[0]
		if choice.FinishReason != "" {
			finishReason = choice.FinishReason
		}
		flushText(choice.Delta.Content)
		for _, tc := range choice.Delta.ToolCalls {
			acc, ok := toolCalls[tc.Index]
			if !ok {
				acc = &accumulatingToolCall{}
				toolCalls[tc.Index] = acc
			}
			if tc.ID != "" {
				acc.id = tc.ID
			}
			if tc.Function.Name != "" {
				acc.name = tc.Function.Name
			}
			if tc.Function.Arguments != "" {
				acc.arguments.WriteString(tc.Function.Arguments)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("openrouter stream: %w", err)
	}

	if text := strings.TrimSpace(textBuilder.String()); text != "" {
		state.blocks = append(state.blocks, contentBlock{Type: "text", Text: text})
	}

	indices := make([]int, 0, len(toolCalls))
	for idx := range toolCalls {
		indices = append(indices, idx)
	}
	sort.Ints(indices)
	for _, idx := range indices {
		acc := toolCalls[idx]
		if acc == nil || acc.name == "" {
			continue
		}
		args := json.RawMessage(strings.TrimSpace(acc.arguments.String()))
		if len(args) == 0 {
			args = json.RawMessage("{}")
		}
		id := acc.id
		if id == "" {
			id = fmt.Sprintf("call-%d", idx)
		}
		state.blocks = append(state.blocks, contentBlock{
			Type:  "tool_use",
			ID:    id,
			Name:  acc.name,
			Input: args,
		})
	}

	switch finishReason {
	case "tool_calls":
		state.stopReason = "tool_use"
	case "":
		if len(state.blocks) > 0 {
			for _, b := range state.blocks {
				if b.Type == "tool_use" {
					state.stopReason = "tool_use"
					break
				}
			}
		}
		if state.stopReason == "" {
			state.stopReason = "stop"
		}
	default:
		state.stopReason = finishReason
	}

	return state, nil
}
