package studio

import (
	"strings"
	"testing"
)

func TestParseOpenRouterSSETextDeltas(t *testing.T) {
	body := strings.Join([]string{
		`data: {"choices":[{"delta":{"content":"Hello"}}]}`,
		``,
		`data: {"choices":[{"delta":{"content":" world"}}]}`,
		``,
		`data: {"choices":[{"finish_reason":"stop"}]}`,
		``,
		`data: [DONE]`,
		``,
	}, "\n")

	state, err := parseOpenRouterSSE(strings.NewReader(body), &agentEmitter{
		w:       noopResponseWriter{},
		flusher: noopFlusher{},
	})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(state.blocks) != 1 || state.blocks[0].Text != "Hello world" {
		t.Fatalf("blocks=%+v", state.blocks)
	}
}

func TestAgentStreamEnabledDefault(t *testing.T) {
	t.Setenv("CHOREO_AGENT_STREAM", "")
	if !agentStreamEnabled() {
		t.Fatal("expected streaming enabled by default")
	}
}
