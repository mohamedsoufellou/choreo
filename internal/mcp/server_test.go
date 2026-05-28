package mcp

import (
	"context"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/mohamedsoufellou/choreo/internal/devicectl"
	"github.com/mohamedsoufellou/choreo/pkg/core"
	"github.com/mohamedsoufellou/choreo/pkg/driver/mock"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	return &Server{
		cfg: Config{
			RootDir: t.TempDir(),
			CreateDriver: func(deviceID, platform, driver, appFile string) (core.Driver, func(), *core.PlatformInfo, error) {
				d := mock.New(mock.Config{Platform: platform, DeviceID: deviceID})
				return d, func() {}, d.GetPlatformInfo(), nil
			},
		},
		session: newSession(),
	}
}

func TestAttachAndDeviceStatus(t *testing.T) {
	s := testServer(t)
	_, out, err := s.toolAttachDevice(context.Background(), &mcp.CallToolRequest{}, attachDeviceIn{
		DeviceID: "mock-device",
		Platform: "mock",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Attached {
		t.Fatal("expected attached")
	}

	_, status, err := s.toolDeviceStatus(context.Background(), &mcp.CallToolRequest{}, emptyIn{})
	if err != nil {
		t.Fatal(err)
	}
	if status["attached"] != true {
		t.Fatalf("status = %#v", status)
	}
}

func TestPerformStepRequiresAttach(t *testing.T) {
	s := testServer(t)
	res, _, err := s.toolPerformStep(context.Background(), &mcp.CallToolRequest{}, performStepIn{
		YAML: "- back",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res == nil || !res.IsError {
		t.Fatal("expected tool error when not attached")
	}
}

func TestPerformStepOnMockDriver(t *testing.T) {
	s := testServer(t)
	if _, err := s.attachDevice("mock-device", "mock", "mock", ""); err != nil {
		t.Fatal(err)
	}

	_, out, err := s.toolPerformStep(context.Background(), &mcp.CallToolRequest{}, performStepIn{
		YAML: "- back",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out["success"] != true {
		t.Fatalf("out = %#v", out)
	}
}

func TestScreenshotReturnsImage(t *testing.T) {
	s := testServer(t)
	if _, err := s.attachDevice("mock-device", "mock", "mock", ""); err != nil {
		t.Fatal(err)
	}

	res, _, err := s.toolScreenshot(context.Background(), &mcp.CallToolRequest{}, emptyIn{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Content) < 2 {
		t.Fatalf("expected text + image content, got %d blocks", len(res.Content))
	}
	if _, ok := res.Content[1].(*mcp.ImageContent); !ok {
		t.Fatalf("second block type = %T", res.Content[1])
	}
}

func TestTapExecutesStep(t *testing.T) {
	s := testServer(t)
	if _, err := s.attachDevice("mock-device", "mock", "mock", ""); err != nil {
		t.Fatal(err)
	}

	_, out, err := s.toolTap(context.Background(), &mcp.CallToolRequest{}, tapIn{X: 100, Y: 200})
	if err != nil {
		t.Fatal(err)
	}
	if out["success"] != true {
		t.Fatalf("out = %#v", out)
	}
}

func TestGetUITree(t *testing.T) {
	s := testServer(t)
	if _, err := s.attachDevice("mock-device", "mock", "mock", ""); err != nil {
		t.Fatal(err)
	}

	_, out, err := s.toolGetUITree(context.Background(), &mcp.CallToolRequest{}, emptyIn{})
	if err != nil {
		t.Fatal(err)
	}
	if out["tree"] == "" {
		t.Fatal("expected tree text")
	}
}

func TestDetachClearsSession(t *testing.T) {
	s := testServer(t)
	if _, err := s.attachDevice("mock-device", "mock", "mock", ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.toolDetachDevice(context.Background(), &mcp.CallToolRequest{}, emptyIn{}); err != nil {
		t.Fatal(err)
	}
	_, _, attached := s.session.snapshot()
	if attached {
		t.Fatal("expected detached session")
	}
}

func TestPerformStepRejectsMultipleSteps(t *testing.T) {
	s := testServer(t)
	if _, err := s.attachDevice("mock-device", "mock", "mock", ""); err != nil {
		t.Fatal(err)
	}
	res, _, err := s.toolPerformStep(context.Background(), &mcp.CallToolRequest{}, performStepIn{
		YAML: "- back\n- back",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res == nil || !res.IsError {
		t.Fatal("expected error for multiple steps")
	}
}

func TestDeviceActionSwipe(t *testing.T) {
	s := testServer(t)
	if _, err := s.attachDevice("mock-device", "mock", "mock", ""); err != nil {
		t.Fatal(err)
	}
	_, out, err := s.toolDeviceAction(context.Background(), &mcp.CallToolRequest{}, devicectl.ActionRequest{
		Action: "swipe",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out["success"] != true {
		t.Fatalf("out = %#v", out)
	}
}

// Ensure perform_step accepts unrestricted step types (not exploration-limited).
func TestPerformStepClearState(t *testing.T) {
	s := testServer(t)
	if _, err := s.attachDevice("mock-device", "mock", "mock", ""); err != nil {
		t.Fatal(err)
	}
	res, out, err := s.toolPerformStep(context.Background(), &mcp.CallToolRequest{}, performStepIn{
		YAML: "- clearState: com.example.app",
	})
	if err != nil {
		t.Fatal(err)
	}
	// mock driver executes clearState successfully
	if res != nil && res.IsError {
		t.Fatalf("clearState should be allowed: out=%#v", out)
	}
}
