package studio

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestDeriveScreenKeyFingerprintCollision(t *testing.T) {
	accountFP := screenFingerprint([]DiscoveredElement{
		{Text: "Go back", ID: "Go back"},
		{Text: "Account", ID: "Account"},
	})
	checkoutFP := screenFingerprint([]DiscoveredElement{
		{Text: "Go back", ID: "Go back"},
		{Text: "Place order", ID: "Place order"},
	})
	if accountFP == checkoutFP {
		t.Fatal("expected distinct fingerprints for different screens")
	}

	existing := map[string]ScreenEntry{
		"go-back": {Fingerprint: accountFP},
	}

	checkoutElements := []DiscoveredElement{
		{Text: "Go back", ID: "Go back"},
		{Text: "Place order", ID: "Place order"},
	}
	key := deriveScreenKey("", "", checkoutElements, existing)
	want := "screen-" + checkoutFP
	if key != want {
		t.Fatalf("key = %q, want %q", key, want)
	}
}

func TestSpecStepsMatchJournal(t *testing.T) {
	journal := []string{"launchapp", `tapon: "login"`, `tapon: "cart"`}
	model := []string{`tapon: "login"`, `tapon: "cart"`}
	if !specStepsMatchJournal(journal, model) {
		t.Fatal("expected model to match as subsequence")
	}
	if specStepsMatchJournal(journal, []string{"tapon: \"other\""}) {
		t.Fatal("expected mismatch")
	}
}

func TestSubmitFlowSpecUsesRecordedSteps(t *testing.T) {
	s := testServerWithDriver(t, &agentMockDriver{})
	s.resetAgentJournal()
	s.journalRecord("- tapOn: Login", "tapOn: Login")
	s.journalRecord("- tapOn: Cart", "tapOn: Cart")

	actx := AgentContext{AppID: "com.test.app", WorkspaceRoot: s.opts.RootDir}
	emit := testEmitter()
	out, err := s.toolSubmitFlowSpec(json.RawMessage(`{"name":"recorded-flow","appId":"com.test.app"}`), emit, actx)
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	m := out.(map[string]any)
	if m["usedRecordedSteps"] != true {
		t.Fatalf("expected usedRecordedSteps: %v", m)
	}
	path := resolveFlowPath(s.opts.RootDir, "flows/recorded-flow.yaml")
	data, err := os.ReadFile(path) //#nosec G304
	if err != nil {
		t.Fatalf("read flow: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "tapOn: Login") || !strings.Contains(content, "tapOn: Cart") {
		t.Fatalf("unexpected content: %q", content)
	}
	if strings.Contains(content, "Book Eid") {
		t.Fatal("unexpected foreign step in flow")
	}
}

func TestSubmitFlowSpecWarnsOnStepDiff(t *testing.T) {
	s := testServerWithDriver(t, &agentMockDriver{})
	s.resetAgentJournal()
	s.journalRecord("- tapOn: Login", "tapOn: Login")

	actx := AgentContext{AppID: "com.test.app", WorkspaceRoot: s.opts.RootDir}
	out, err := s.toolSubmitFlowSpec(json.RawMessage(`{
		"name":"warn-flow",
		"appId":"com.test.app",
		"steps":["tapOn: Other"]
	}`), testEmitter(), actx)
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	m := out.(map[string]any)
	if m["stepDiffWarning"] == nil {
		t.Fatalf("expected stepDiffWarning: %v", m)
	}
}

func TestGetRecordedStepsIncludesTaskContext(t *testing.T) {
	s := testServerWithDriver(t, &agentMockDriver{})
	s.resetAgentJournal()
	s.journalSetLastScreenKey("checkout")
	s.journalSetLastAction("tapOn: Pay")
	s.journalRecord("- tapOn: Pay", "tapOn: Pay")

	out, err := s.toolGetRecordedSteps(AgentContext{CurrentTask: "create flow until payment"})
	if err != nil {
		t.Fatalf("get_recorded_steps: %v", err)
	}
	m := out.(map[string]any)
	if m["userTask"] != "create flow until payment" {
		t.Fatalf("userTask = %v", m["userTask"])
	}
	if m["lastScreen"] != "checkout" {
		t.Fatalf("lastScreen = %v", m["lastScreen"])
	}
	if m["suggestion"] == "" {
		t.Fatal("expected suggestion")
	}
}

func TestAgentMaxExploreStepsDefault(t *testing.T) {
	t.Setenv("CHOREO_AGENT_MAX_EXPLORE_STEPS", "")
	if got := agentMaxExploreSteps(); got != defaultAgentMaxExploreSteps {
		t.Fatalf("default=%d got=%d", defaultAgentMaxExploreSteps, got)
	}
}

func TestAgentMaxExploreStepsEnv(t *testing.T) {
	t.Setenv("CHOREO_AGENT_MAX_EXPLORE_STEPS", "50")
	if got := agentMaxExploreSteps(); got != 50 {
		t.Fatalf("got=%d", got)
	}
}
