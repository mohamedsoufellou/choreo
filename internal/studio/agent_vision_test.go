package studio

import "testing"

func TestOpenRouterDeepSeekNoVision(t *testing.T) {
	if openRouterModelSupportsVision("deepseek/deepseek-v4-flash:free") {
		t.Fatal("expected free deepseek flash to be text-only")
	}
	if openRouterModelSupportsVision("deepseek/deepseek-v4-flash") {
		t.Fatal("expected deepseek flash to be text-only")
	}
}

func TestOpenRouterClaudeHasVision(t *testing.T) {
	if !openRouterModelSupportsVision("anthropic/claude-sonnet-4") {
		t.Fatal("expected claude on openrouter to support vision")
	}
}

func TestStripAllVisionFromMessages(t *testing.T) {
	msgs := []anthropicMessage{
		{Role: "user", Content: []map[string]any{
			{"type": "tool_result", "tool_use_id": "t1", "content": []map[string]any{
				{"type": "text", "text": "ok"},
				{"type": "image", "source": map[string]any{"media_type": "image/jpeg", "data": "abc"}},
			}},
		}},
	}
	out := stripAllVisionFromMessages(msgs)
	content := out[0].Content.([]map[string]any)
	inner := content[0]["content"].([]map[string]any)
	for _, block := range inner {
		if block["type"] == "image" {
			t.Fatal("expected images stripped")
		}
	}
}

func TestBuildToolResultMessageWithVisionDisabled(t *testing.T) {
	msg := buildToolResultMessageWithVision("id", "observe_screen", agentToolOutcome{
		Result: map[string]string{"ok": "1"},
		Images: []agentImageBlock{{MediaType: "image/jpeg", Data: "abc"}},
	}, false)
	content := msg["content"].(string)
	if content == "" {
		t.Fatal("expected text content")
	}
	if _, ok := msg["content"].([]map[string]any); ok {
		t.Fatal("expected no image blocks when vision disabled")
	}
}

func TestAnthropicMessagesToOpenAIStripsImagesWhenDisabled(t *testing.T) {
	msgs := []anthropicMessage{
		{Role: "user", Content: []map[string]any{
			{"type": "tool_result", "tool_use_id": "t1", "content": []map[string]any{
				{"type": "text", "text": "screen data"},
				{"type": "image", "source": map[string]any{"media_type": "image/jpeg", "data": "abc"}},
			}},
		}},
	}
	out := anthropicMessagesToOpenAI("", msgs, false)
	if len(out) != 1 {
		t.Fatalf("expected 1 message, got %d", len(out))
	}
	if openAIMessagesContainImages(out) {
		t.Fatal("expected no image_url in converted messages")
	}
}

func TestStripImageURLsFromOpenAIMessages(t *testing.T) {
	msgs := []openAIMessage{{
		Role: "tool",
		Content: []map[string]any{
			{"type": "text", "text": "ok"},
			{"type": "image_url", "image_url": map[string]any{"url": "data:image/jpeg;base64,abc"}},
		},
	}}
	out := stripImageURLsFromOpenAIMessages(msgs)
	if openAIMessagesContainImages(out) {
		t.Fatal("expected images stripped")
	}
}

func TestIsOpenRouterImageInputError(t *testing.T) {
	body := `{"error":{"message":"No endpoints found that support image input","code":404}}`
	if !isOpenRouterImageInputError(body) {
		t.Fatal("expected image input error detection")
	}
}
