package studio

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"testing"
	"time"

	"github.com/mohamedsoufellou/choreo/pkg/core"
	"github.com/mohamedsoufellou/choreo/pkg/flow"
)

func TestSanitizeAppID(t *testing.T) {
	if got := sanitizeAppID("com.example.app"); got != "com.example.app" {
		t.Fatalf("got %q", got)
	}
	if got := sanitizeAppID(""); got != "unknown-app" {
		t.Fatalf("empty got %q", got)
	}
}

func TestScreenFingerprintStable(t *testing.T) {
	els := []DiscoveredElement{
		{Text: "Login", ID: "btn"},
		{Text: "Email", ID: "email"},
	}
	a := screenFingerprint(els)
	b := screenFingerprint([]DiscoveredElement{
		{Text: "Email", ID: "email"},
		{Text: "Login", ID: "btn"},
	})
	if a == "" || a != b {
		t.Fatalf("fingerprints differ: %q vs %q", a, b)
	}
}

func TestMergeElementsDedupes(t *testing.T) {
	out := mergeElements(
		[]DiscoveredElement{{Text: "A", ID: "1"}},
		[]DiscoveredElement{{Text: "A", ID: "1"}, {Text: "B", ID: "2"}},
	)
	if len(out) != 2 {
		t.Fatalf("expected 2 elements, got %d", len(out))
	}
}

func TestCompactAppMapSummary(t *testing.T) {
	m := &AppMap{
		AppID:    "com.test.app",
		Platform: "ios",
		Screens: map[string]ScreenEntry{
			"login": {
				Elements: []DiscoveredElement{{Text: "Sign In", ID: "btn"}},
			},
		},
		Nav: []NavEdge{{From: "home", Step: "tapOn: Sign In", To: "login"}},
	}
	s := compactAppMapSummary(m, ".choreo/apps/com-test-app.yaml", "login")
	if s == "" {
		t.Fatal("expected summary")
	}
}

func TestBuildToolResultMessageWithImage(t *testing.T) {
	msg := buildToolResultMessage("tool-1", "observe_screen", agentToolOutcome{
		Result: map[string]any{"ok": true},
		Images: []agentImageBlock{{MediaType: "image/jpeg", Data: "abc123"}},
	})
	if msg["tool_use_id"] != "tool-1" {
		t.Fatalf("unexpected id: %v", msg["tool_use_id"])
	}
	content, ok := msg["content"].([]map[string]any)
	if !ok || len(content) != 2 {
		t.Fatalf("expected 2 content blocks, got %T %v", msg["content"], msg["content"])
	}
	if content[1]["type"] != "image" {
		t.Fatalf("expected image block")
	}
}

func TestPerformStepRejectsDestructive(t *testing.T) {
	s := testServerWithDriver(t, &agentMockDriver{})
	s.resetAgentJournal()
	_, err := s.toolPerformStep(json.RawMessage(`{"yaml":"- clearState: com.foo"}`), testEmitter(), AgentContext{})
	if err == nil {
		t.Fatal("expected error for clearState")
	}
}

func testEmitter() *agentEmitter {
	return &agentEmitter{w: noopResponseWriter{}, flusher: noopFlusher{}}
}

type noopResponseWriter struct{}

func (noopResponseWriter) Header() http.Header         { return http.Header{} }
func (noopResponseWriter) Write(b []byte) (int, error) { return len(b), nil }
func (noopResponseWriter) WriteHeader(int)             {}

type noopFlusher struct{}

func (noopFlusher) Flush() {}

func TestPerformStepRecordsJournal(t *testing.T) {
	s := testServerWithDriver(t, &agentMockDriver{})
	s.resetAgentJournal()
	emit := testEmitter()
	out, err := s.toolPerformStep(json.RawMessage(`{"yaml":"- waitForAnimationToEnd"}`), emit, AgentContext{})
	if err != nil {
		t.Fatalf("perform_step: %v", err)
	}
	m := out.(map[string]any)
	if m["success"] != true {
		t.Fatalf("expected success, got %v", m)
	}
	steps := s.journalSteps()
	if len(steps) != 1 {
		t.Fatalf("expected 1 recorded step, got %d", len(steps))
	}
}

func TestEnsureAgentExploreTimeoutWithTurboNoDeadlock(t *testing.T) {
	s := testServerWithDriver(t, &agentMockDriver{})
	s.setAgentChatTurbo(true)
	defer s.setAgentChatTurbo(false)

	done := make(chan struct{})
	go func() {
		_ = s.ensureAgentExploreTimeout(&flow.TapOnStep{Selector: flow.Selector{Text: "Go"}})
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("ensureAgentExploreTimeout deadlocked with turbo enabled")
	}
}

type agentMockDriver struct {
	executeFunc    func(step flow.Step) *core.CommandResult
	screenshotFunc func() ([]byte, error)
	hierarchyFunc  func() ([]byte, error)
	stateFunc      func() *core.StateSnapshot
	platformFunc   func() *core.PlatformInfo
}

func (d *agentMockDriver) Execute(step core.Step) *core.CommandResult {
	if d.executeFunc != nil {
		return d.executeFunc(step)
	}
	return &core.CommandResult{Success: true, Message: "ok"}
}

func (d *agentMockDriver) Screenshot() ([]byte, error) {
	if d.screenshotFunc != nil {
		return d.screenshotFunc()
	}
	return makeTestPNGBytes(), nil
}

func (d *agentMockDriver) Hierarchy() ([]byte, error) {
	if d.hierarchyFunc != nil {
		return d.hierarchyFunc()
	}
	return []byte(`{"children":[{"text":"Login","id":"btn","visible":true}]}`), nil
}

func (d *agentMockDriver) GetState() *core.StateSnapshot {
	if d.stateFunc != nil {
		return d.stateFunc()
	}
	return &core.StateSnapshot{AppState: "foreground", CurrentActivity: "MainActivity"}
}

func (d *agentMockDriver) GetPlatformInfo() *core.PlatformInfo {
	if d.platformFunc != nil {
		return d.platformFunc()
	}
	return &core.PlatformInfo{Platform: "android", AppID: "com.test.app"}
}

func (d *agentMockDriver) SetFindTimeout(ms int)              {}
func (d *agentMockDriver) SetWaitForIdleTimeout(ms int) error { return nil }
func (d *agentMockDriver) SetContext(ctx context.Context)     {}

func testServerWithDriver(t *testing.T, driver core.Driver) *Server {
	t.Helper()
	s := &Server{
		opts:    Options{RootDir: t.TempDir()},
		session: newSession(&StudioConfig{}),
	}
	s.session.setDriver(driver, func() {}, driver.GetPlatformInfo())
	return s
}

func makeTestPNGBytes() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}

func TestAppMapSaveLoad(t *testing.T) {
	dir := t.TempDir()
	path := appMapPath(dir, "com.test.app")
	m := &AppMap{
		AppID:   "com.test.app",
		Screens: map[string]ScreenEntry{"home": {Elements: []DiscoveredElement{{Text: "Go"}}}},
		Paths:   map[string]PathEntry{},
	}
	if err := saveAppMap(path, m); err != nil {
		t.Fatalf("save: %v", err)
	}
	loaded, err := loadAppMap(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(loaded.Screens) != 1 {
		t.Fatalf("expected 1 screen, got %d", len(loaded.Screens))
	}
}

func TestObserveScreenUsesCache(t *testing.T) {
	s := testServerWithDriver(t, &agentMockDriver{})
	s.resetAgentJournal()
	actx := AgentContext{AppID: "com.test.app", Attached: true, WorkspaceRoot: s.opts.RootDir}

	// first observe — full capture
	_, images, err := s.toolObserveScreen(json.RawMessage(`{}`), actx)
	if err != nil {
		t.Fatalf("observe 1: %v", err)
	}
	if len(images) == 0 {
		t.Fatal("expected screenshot on first observe")
	}

	// second observe — should hit cache (same hierarchy)
	out, images2, err := s.toolObserveScreen(json.RawMessage(`{}`), actx)
	if err != nil {
		t.Fatalf("observe 2: %v", err)
	}
	if len(images2) != 0 {
		t.Fatal("expected no screenshot on cached observe")
	}
	m := out.(map[string]any)
	if m["fromCache"] != true {
		t.Fatalf("expected fromCache, got %v", m["fromCache"])
	}
}
