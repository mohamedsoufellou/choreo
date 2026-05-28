package studio

import (
	"encoding/json"
	"testing"
)

func TestAnthropicMessagesToOpenAI(t *testing.T) {
	msgs := []anthropicMessage{
		{Role: "user", Content: "hello"},
		{Role: "assistant", Content: []map[string]any{
			{"type": "text", "text": "hi"},
			{"type": "tool_use", "id": "call_1", "name": "list_flows", "input": map[string]any{}},
		}},
		{Role: "user", Content: []map[string]any{
			{"type": "tool_result", "tool_use_id": "call_1", "content": `{"flows":[]}`},
		}},
	}

	out := anthropicMessagesToOpenAI("system prompt", msgs, true)
	if len(out) != 4 {
		t.Fatalf("expected 4 openai messages, got %d", len(out))
	}
	if out[0].Role != "system" || out[0].Content != "system prompt" {
		t.Fatalf("unexpected system message: %+v", out[0])
	}
	if out[1].Role != "user" || out[1].Content != "hello" {
		t.Fatalf("unexpected user message: %+v", out[1])
	}
	if out[2].Role != "assistant" || len(out[2].ToolCalls) != 1 || out[2].ToolCalls[0].Function.Name != "list_flows" {
		t.Fatalf("unexpected assistant message: %+v", out[2])
	}
	if out[3].Role != "tool" || out[3].ToolCallID != "call_1" {
		t.Fatalf("unexpected tool message: %+v", out[3])
	}
}

func TestParseOpenRouterMessageToolCalls(t *testing.T) {
	body := []byte(`{
		"choices":[{"message":{"role":"assistant","content":"working","tool_calls":[{"id":"call_abc","type":"function","function":{"name":"read_flow","arguments":"{\"path\":\"flows/a.yaml\"}"}}]},"finish_reason":"tool_calls"}],
		"usage":{"prompt_tokens":10,"completion_tokens":5}
	}`)
	state, err := parseOpenRouterMessage(body, nil)
	if err != nil {
		t.Fatal(err)
	}
	if state.stopReason != "tool_use" {
		t.Fatalf("stopReason=%q", state.stopReason)
	}
	if len(state.blocks) != 2 {
		t.Fatalf("blocks=%d", len(state.blocks))
	}
	if state.blocks[1].Name != "read_flow" {
		t.Fatalf("tool name=%q", state.blocks[1].Name)
	}
	var args map[string]any
	if err := json.Unmarshal(state.blocks[1].Input, &args); err != nil {
		t.Fatal(err)
	}
	if args["path"] != "flows/a.yaml" {
		t.Fatalf("args=%v", args)
	}
}

func TestSettingsDefaultsOpenRouter(t *testing.T) {
	s := StudioSettings{}
	normalizeSettings(&s)
	if s.EffectiveProvider() != providerOpenRouter {
		t.Fatalf("provider=%q", s.EffectiveProvider())
	}
	if s.EffectiveModel() != defaultOpenRouterModel {
		t.Fatalf("model=%q", s.EffectiveModel())
	}
}
