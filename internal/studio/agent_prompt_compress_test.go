package studio

import (
	"testing"
)

func TestCompactYAMLForPrompt_JSON(t *testing.T) {
	in := "appId: com.test.app\n---\n- launchApp\n- tapOn: Login\n"
	out := compactYAMLForPrompt(in, 4096)
	if out == "" || out[0] != '{' {
		t.Fatalf("expected JSON object, got %q", out)
	}
}

func TestCompactYAMLForPrompt_TruncatesRaw(t *testing.T) {
	in := "not: [valid: yaml: {{"
	out := compactYAMLForPrompt(in, 10)
	if len(out) <= 10 {
		t.Fatalf("expected truncated suffix, got %q", out)
	}
}

func TestBuildAgentSystemBlocks_CacheWhenEnabled(t *testing.T) {
	t.Setenv("CHOREO_AGENT_PROMPT_CACHE", "true")
	blocks := buildAgentSystemBlocks(AgentContext{})
	arr, ok := blocks.([]anthropicSystemBlock)
	if !ok {
		t.Fatalf("expected []anthropicSystemBlock, got %T", blocks)
	}
	if len(arr) == 0 {
		t.Fatal("expected at least one block")
	}
	if estimatePromptTokens(arr[0].Text) >= agentCacheMinTokens {
		if arr[0].CacheControl == nil {
			t.Fatal("expected cache_control on static block above threshold")
		}
	}
}

func TestBuildAgentSystemBlocks_LegacyStringWhenDisabled(t *testing.T) {
	t.Setenv("CHOREO_AGENT_PROMPT_CACHE", "false")
	blocks := buildAgentSystemBlocks(AgentContext{AppID: "com.test"})
	s, ok := blocks.(string)
	if !ok || s == "" {
		t.Fatalf("expected string system prompt, got %T", blocks)
	}
}

func TestBuildAgentSystemDynamicContext_CompressesEditor(t *testing.T) {
	ctx := AgentContext{
		FileContent: "appId: com.test\n---\n- tapOn: Go\n",
		ValidationErrors: []AgentValidationError{
			{Line: 1, Message: "bad step"},
		},
	}
	out := buildAgentSystemDynamicContext(ctx)
	if out == "" {
		t.Fatal("expected dynamic context")
	}
	if containsSubstring(out, "```yaml") {
		t.Fatalf("should not use markdown fences, got %q", out)
	}
}

func containsSubstring(s, sub string) bool {
	return len(s) >= len(sub) && searchSubstring(s, sub)
}

func searchSubstring(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
