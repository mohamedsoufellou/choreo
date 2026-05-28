package studio

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestPruneAnthropicConversation_LimitsSize(t *testing.T) {
	msgs := make([]anthropicMessage, 0, 50)
	for i := 0; i < 50; i++ {
		msgs = append(msgs, anthropicMessage{Role: "user", Content: fmt.Sprintf("msg %d", i)})
	}
	out := pruneAnthropicConversation(msgs)
	if len(out) > agentMaxAnthropicMsgs {
		t.Fatalf("expected <= %d got %d", agentMaxAnthropicMsgs, len(out))
	}
}

func TestPruneAnthropicConversation_PreservesToolPair(t *testing.T) {
	var prefix []anthropicMessage
	for i := 0; i < agentMaxAnthropicMsgs; i++ {
		prefix = append(prefix, anthropicMessage{Role: "user", Content: fmt.Sprintf("old %d", i)})
	}
	msgs := append(
		prefix,
		anthropicMessage{Role: "assistant", Content: []any{
			map[string]any{"type": "tool_use", "id": "t1", "name": "observe_screen", "input": map[string]any{}},
		}},
		anthropicMessage{Role: "user", Content: []map[string]any{
			{"type": "tool_result", "tool_use_id": "t1", "content": `{"screen":"home"}`},
		}},
		anthropicMessage{Role: "assistant", Content: "done"},
	)
	out := pruneAnthropicConversation(msgs)
	for i, m := range out {
		if isToolResultMessage(m) {
			if i == 0 {
				t.Fatal("pruned transcript starts with orphaned tool_result")
			}
			if out[i-1].Role != "assistant" {
				t.Fatalf("tool_result not preceded by assistant at %d", i)
			}
		}
	}
}

func TestShrinkToolResultText(t *testing.T) {
	long := strings.Repeat("a", agentMaxToolResultChars+100)
	out := shrinkToolResultText(long)
	if len(out) >= len(long) {
		t.Fatalf("expected shrink, len=%d", len(out))
	}
}

func TestAnthropicRequestBody_SystemBlocksJSON(t *testing.T) {
	t.Setenv("CHOREO_AGENT_PROMPT_CACHE", "true")
	system := buildAgentSystemBlocks(AgentContext{})
	body := anthropicRequestBody{
		Model:     "claude-sonnet-4-20250514",
		MaxTokens: 1024,
		System:    system,
		Messages:  []anthropicMessage{{Role: "user", Content: "hi"}},
	}
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if estimatePromptTokens(buildAgentSystemStaticPrompt()) >= agentCacheMinTokens && !strings.Contains(string(data), `"cache_control"`) {
		t.Fatalf("expected cache_control in JSON: %s", string(data))
	}
}
