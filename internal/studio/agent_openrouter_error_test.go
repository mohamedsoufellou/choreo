package studio

import (
	"net/http"
	"testing"
)

func TestFriendlyOpenRouterInsufficientCredits(t *testing.T) {
	body := `{"error":{"message":"Provider returned error","code":402,"metadata":{"raw":"{\"error\":{\"type\":\"insufficient_quota\"}}"}}}`
	msg := friendlyOpenRouterError(http.StatusPaymentRequired, body)
	if msg == "" || msg == body {
		t.Fatalf("expected friendly message, got %q", msg)
	}
	if !containsAll(msg, "free", "deepseek/deepseek-v4-flash:free") {
		t.Fatalf("expected free model hint, got %q", msg)
	}
}

func containsAll(s string, parts ...string) bool {
	for _, p := range parts {
		if !contains(s, p) {
			return false
		}
	}
	return true
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
