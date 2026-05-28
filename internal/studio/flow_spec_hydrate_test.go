package studio

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestHydrateFlowSpec_Minimal(t *testing.T) {
	spec := FlowSpec{
		Name:      "smoke-test",
		AppID:     "com.example.app",
		LaunchApp: true,
		Steps: []json.RawMessage{
			json.RawMessage(`"waitForAnimationToEnd"`),
			json.RawMessage(`{"tapOn":"Login"}`),
		},
	}
	out, err := hydrateFlowSpec(spec)
	if err != nil {
		t.Fatalf("hydrate: %v", err)
	}
	if !strings.Contains(out, "appId: com.example.app") {
		t.Fatalf("missing appId: %q", out)
	}
	if !strings.Contains(out, "- launchApp") {
		t.Fatalf("missing launchApp: %q", out)
	}
	if !strings.Contains(out, "tapOn") {
		t.Fatalf("missing tapOn: %q", out)
	}
}

func TestParseFlowSpec_RejectsEmptyName(t *testing.T) {
	_, err := parseFlowSpec(json.RawMessage(`{"steps":["tapOn: Go"]}`))
	if err == nil {
		t.Fatal("expected error for missing name")
	}
}

func TestParseFlowSpec_LaunchOnly(t *testing.T) {
	spec, err := parseFlowSpec(json.RawMessage(`{"name":"boot","launchApp":true}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	out, err := hydrateFlowSpec(spec)
	if err != nil {
		t.Fatalf("hydrate: %v", err)
	}
	if !strings.Contains(out, "- launchApp") {
		t.Fatalf("expected launchApp step: %q", out)
	}
}
