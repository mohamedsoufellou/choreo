package studio

import (
	"testing"
)

func TestStripStaleVisionFromMessages(t *testing.T) {
	msgs := []anthropicMessage{
		{Role: "user", Content: "hi"},
		{Role: "assistant", Content: "ok"},
		{Role: "user", Content: []map[string]any{
			{
				"type": "tool_result", "tool_use_id": "a",
				"content": []map[string]any{
					{"type": "text", "text": "old"},
					{"type": "image", "source": map[string]any{"type": "base64", "data": "abc"}},
				},
			},
		}},
		{Role: "user", Content: []map[string]any{
			{
				"type": "tool_result", "tool_use_id": "b",
				"content": []map[string]any{
					{"type": "text", "text": "new"},
					{"type": "image", "source": map[string]any{"type": "base64", "data": "xyz"}},
				},
			},
		}},
	}
	out := stripStaleVisionFromMessages(msgs)
	old := out[2].Content.([]map[string]any)[0]["content"].([]map[string]any)
	if old[1]["type"] != "text" {
		t.Fatalf("expected old image stripped, got %+v", old[1])
	}
	latest := out[3].Content.([]map[string]any)[0]["content"].([]map[string]any)
	if latest[1]["type"] != "image" {
		t.Fatalf("expected latest image kept, got %+v", latest[1])
	}
}

func TestTrimToolResultObserveScreen(t *testing.T) {
	in := map[string]any{
		"hierarchy":     stringsRepeat("x", 5000),
		"screenSummary": "- Login btn",
	}
	out := trimToolResultForAPI("observe_screen", in).(map[string]any)
	if _, ok := out["hierarchy"]; ok {
		t.Fatal("hierarchy should be removed")
	}
	if out["elements"] != "- Login btn" {
		t.Fatalf("elements = %v", out["elements"])
	}
}

func stringsRepeat(s string, n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = s[0]
	}
	return string(b)
}

func TestJournalScreenshotBudget(t *testing.T) {
	s := &Server{}
	s.resetAgentJournal()
	if !s.journalScreenshotAllowed() {
		t.Fatal("expected allowed")
	}
	s.journalRecordScreenshot()
	s.journalRecordScreenshot()
	if s.journalScreenshotAllowed() {
		t.Fatal("expected budget exhausted")
	}
}
