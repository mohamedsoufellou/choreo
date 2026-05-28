package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/mohamedsoufellou/choreo/internal/devicectl"
	"github.com/mohamedsoufellou/choreo/pkg/core"
	"github.com/mohamedsoufellou/choreo/pkg/emulator"
	"github.com/mohamedsoufellou/choreo/pkg/executor"
	"github.com/mohamedsoufellou/choreo/pkg/flow"
	"github.com/mohamedsoufellou/choreo/pkg/report"
	"github.com/mohamedsoufellou/choreo/pkg/simulator"
)

// Server implements the Choreo emulator MCP tool surface.
type Server struct {
	cfg     Config
	session *Session

	runMu     sync.Mutex
	runCancel context.CancelFunc
}

// Run starts the MCP server on stdio until ctx is cancelled.
func Run(ctx context.Context, cfg Config) error {
	if cfg.CreateDriver == nil {
		return fmt.Errorf("CreateDriver is required")
	}
	if cfg.RootDir == "" {
		cfg.RootDir = "."
	}

	s := &Server{
		cfg:     cfg,
		session: newSession(),
	}

	if deviceID := strings.TrimSpace(cfg.AutoAttachDevice); deviceID != "" {
		if _, err := s.attachDevice(deviceID, cfg.Defaults.Platform, cfg.Defaults.Driver, cfg.Defaults.AppFile); err != nil {
			fmt.Fprintf(os.Stderr, "choreo mcp: auto-attach failed: %v\n", err)
		}
	}

	mcpServer := mcp.NewServer(
		&mcp.Implementation{Name: "choreo", Version: cfg.Defaults.RunnerVersion},
		serverOptions(),
	)
	s.registerTools(mcpServer)

	return mcpServer.Run(ctx, &mcp.StdioTransport{})
}

func serverOptions() *mcp.ServerOptions {
	return &mcp.ServerOptions{
		Logger: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Instructions: "Choreo MCP server for full Android/iOS emulator control. " +
			"Call list_devices, attach_device, then screenshot / get_ui_tree / perform_step / run_flow.",
	}
}

func (s *Server) registerTools(mcpServer *mcp.Server) {
	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "list_devices",
		Description: "List booted Android emulators/devices and iOS simulators available for attach.",
	}, s.toolListDevices)

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "launch_emulator",
		Description: "Boot an Android AVD by name. Returns the emulator serial when ready.",
	}, s.toolLaunchEmulator)

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "attach_device",
		Description: "Attach a driver to a device. Requires deviceId; platform and driver are inferred or taken from defaults.",
	}, s.toolAttachDevice)

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "detach_device",
		Description: "Detach from the current device and release the driver session.",
	}, s.toolDetachDevice)

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "device_status",
		Description: "Get attached device platform info, app state, orientation, and foreground app.",
	}, s.toolDeviceStatus)

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "screenshot",
		Description: "Capture a fresh JPEG screenshot of the attached device plus a JSON summary.",
	}, s.toolScreenshot)

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "get_ui_tree",
		Description: "Return a compact text summary of the on-screen UI hierarchy.",
	}, s.toolGetUITree)

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "get_hierarchy_raw",
		Description: "Return the full raw UI hierarchy (XML or JSON) from the device.",
	}, s.toolGetHierarchyRaw)

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "perform_step",
		Description: "Execute any single Maestro step YAML on the attached device, e.g. `- tapOn: \"Login\"`.",
	}, s.toolPerformStep)

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "tap",
		Description: "Tap at device coordinates {x, y}.",
	}, s.toolTap)

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "device_action",
		Description: "Shorthand device action: back, home, swipe, swipe_coords, launch, stop, kill, wipe, type.",
	}, s.toolDeviceAction)

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "run_flow",
		Description: "Run a Maestro flow YAML file on the attached device synchronously.",
	}, s.toolRunFlow)

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "stop_flow",
		Description: "Cancel an in-progress flow run started by run_flow.",
	}, s.toolStopFlow)

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "list_flows",
		Description: "List Maestro flow YAML files in the workspace.",
	}, s.toolListFlows)

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "read_flow",
		Description: "Read a flow YAML file from the workspace.",
	}, s.toolReadFlow)
}

type emptyIn struct{}

type listDevicesOut struct {
	Devices []devicectl.DeviceSummary `json:"devices"`
	Count   int                       `json:"count"`
}

func (s *Server) toolListDevices(_ context.Context, _ *mcp.CallToolRequest, _ emptyIn) (*mcp.CallToolResult, listDevicesOut, error) {
	devices, err := devicectl.ListDevices()
	if err != nil {
		return toolError(err), listDevicesOut{}, nil
	}
	return nil, listDevicesOut{Devices: devices, Count: len(devices)}, nil
}

type launchEmulatorIn struct {
	AVDName string `json:"avdName" jsonschema:"Android Virtual Device name"`
}

type launchEmulatorOut struct {
	Serial string `json:"serial"`
}

func (s *Server) toolLaunchEmulator(_ context.Context, _ *mcp.CallToolRequest, in launchEmulatorIn) (*mcp.CallToolResult, launchEmulatorOut, error) {
	name := strings.TrimSpace(in.AVDName)
	if name == "" {
		return toolError(fmt.Errorf("avdName is required")), launchEmulatorOut{}, nil
	}
	mgr := emulator.NewManager()
	serial, err := mgr.Start(name, 5*time.Minute)
	if err != nil {
		return toolError(err), launchEmulatorOut{}, nil
	}
	return nil, launchEmulatorOut{Serial: serial}, nil
}

type attachDeviceIn struct {
	DeviceID string `json:"deviceId" jsonschema:"Device serial or simulator UDID"`
	Platform string `json:"platform,omitempty" jsonschema:"android or ios"`
	Driver   string `json:"driver,omitempty" jsonschema:"uiautomator2, devicelab, wda, or appium"`
	AppFile  string `json:"appFile,omitempty" jsonschema:"Optional app binary to install"`
}

type attachDeviceOut struct {
	Attached     bool               `json:"attached"`
	PlatformInfo *core.PlatformInfo `json:"platformInfo,omitempty"`
}

func (s *Server) toolAttachDevice(_ context.Context, _ *mcp.CallToolRequest, in attachDeviceIn) (*mcp.CallToolResult, attachDeviceOut, error) {
	info, err := s.attachDevice(in.DeviceID, in.Platform, in.Driver, in.AppFile)
	if err != nil {
		return toolError(err), attachDeviceOut{}, nil
	}
	return nil, attachDeviceOut{Attached: true, PlatformInfo: info}, nil
}

func (s *Server) attachDevice(deviceID, platform, driverName, appFile string) (*core.PlatformInfo, error) {
	deviceID = strings.TrimSpace(deviceID)
	if deviceID == "" {
		return nil, fmt.Errorf("deviceId is required")
	}
	if platform == "" {
		platform = inferPlatform(deviceID)
	}
	if platform == "" {
		return nil, fmt.Errorf("could not infer platform; set platform explicitly")
	}
	if driverName == "" {
		driverName = s.cfg.Defaults.Driver
	}
	if appFile == "" {
		appFile = s.cfg.Defaults.AppFile
	}

	driver, cleanup, info, err := s.cfg.CreateDriver(deviceID, platform, driverName, appFile)
	if err != nil {
		return nil, err
	}
	if err := devicectl.EnsureTapSession(driver); err != nil {
		cleanup()
		return nil, err
	}
	if appID := devicectl.DetectForegroundAppID(driver); appID != "" && info != nil {
		info.AppID = appID
	}
	s.session.attach(driver, cleanup, info)
	return info, nil
}

func inferPlatform(deviceID string) string {
	if strings.HasPrefix(deviceID, "emulator-") {
		return "android"
	}
	if simulator.IsSimulator(deviceID) {
		return "ios"
	}
	return ""
}

func (s *Server) toolDetachDevice(_ context.Context, _ *mcp.CallToolRequest, _ emptyIn) (*mcp.CallToolResult, map[string]string, error) {
	s.stopFlow()
	s.session.detach()
	return nil, map[string]string{"status": "detached"}, nil
}

func (s *Server) toolDeviceStatus(_ context.Context, _ *mcp.CallToolRequest, _ emptyIn) (*mcp.CallToolResult, map[string]any, error) {
	driver, info, attached := s.session.snapshot()
	out := map[string]any{"attached": attached}
	if !attached || driver == nil {
		out["message"] = "No device attached"
		return nil, out, nil
	}
	if info != nil {
		out["platform"] = info.Platform
		out["osVersion"] = info.OSVersion
		out["deviceName"] = info.DeviceName
		out["deviceId"] = info.DeviceID
		out["isSimulator"] = info.IsSimulator
		out["screenWidth"] = info.ScreenWidth
		out["screenHeight"] = info.ScreenHeight
		if fg := devicectl.DetectForegroundAppID(driver); fg != "" {
			out["foregroundAppId"] = fg
		} else if info.AppID != "" {
			out["foregroundAppId"] = info.AppID
		}
	}
	if state := driver.GetState(); state != nil {
		out["appState"] = state.AppState
		out["orientation"] = state.Orientation
		out["keyboardVisible"] = state.KeyboardVisible
		out["currentActivity"] = state.CurrentActivity
		out["currentScreen"] = state.CurrentScreen
		if state.FocusedElement != nil {
			out["focusedElement"] = state.FocusedElement.Text
		}
	}
	return nil, out, nil
}

func (s *Server) toolScreenshot(_ context.Context, _ *mcp.CallToolRequest, _ emptyIn) (*mcp.CallToolResult, struct{}, error) {
	driver, err := s.session.requireDriver()
	if err != nil {
		return toolError(err), struct{}{}, nil
	}
	jpeg, info, err := devicectl.EncodeScreenshot(driver)
	if err != nil {
		return toolError(err), struct{}{}, nil
	}

	summary := map[string]any{"format": "jpeg"}
	if info != nil {
		summary["platform"] = info.Platform
		summary["deviceId"] = info.DeviceID
		summary["width"] = info.ScreenWidth
		summary["height"] = info.ScreenHeight
		if info.AppID != "" {
			summary["appId"] = info.AppID
		}
	}
	summaryJSON, _ := json.Marshal(summary)

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: string(summaryJSON)},
			&mcp.ImageContent{MIMEType: "image/jpeg", Data: jpeg},
		},
	}, struct{}{}, nil
}

func (s *Server) toolGetUITree(_ context.Context, _ *mcp.CallToolRequest, _ emptyIn) (*mcp.CallToolResult, map[string]any, error) {
	driver, err := s.session.requireDriver()
	if err != nil {
		return toolError(err), nil, nil
	}
	raw, err := driver.Hierarchy()
	if err != nil {
		return toolError(err), nil, nil
	}
	elements, activity, screen := devicectl.ParseHierarchy(raw)
	return nil, map[string]any{
		"tree":     devicectl.CompactHierarchy(raw),
		"elements": elements,
		"activity": activity,
		"screen":   screen,
	}, nil
}

type hierarchyRawOut struct {
	Content  string `json:"content"`
	ByteSize int    `json:"byteSize"`
}

func (s *Server) toolGetHierarchyRaw(_ context.Context, _ *mcp.CallToolRequest, _ emptyIn) (*mcp.CallToolResult, hierarchyRawOut, error) {
	driver, err := s.session.requireDriver()
	if err != nil {
		return toolError(err), hierarchyRawOut{}, nil
	}
	raw, err := driver.Hierarchy()
	if err != nil {
		return toolError(err), hierarchyRawOut{}, nil
	}
	return nil, hierarchyRawOut{Content: string(raw), ByteSize: len(raw)}, nil
}

type performStepIn struct {
	YAML string `json:"yaml" jsonschema:"Single Maestro step YAML with leading dash"`
}

func (s *Server) toolPerformStep(_ context.Context, _ *mcp.CallToolRequest, in performStepIn) (*mcp.CallToolResult, map[string]any, error) {
	driver, err := s.session.requireDriver()
	if err != nil {
		return toolError(err), nil, nil
	}
	yaml := strings.TrimSpace(in.YAML)
	if yaml == "" {
		return toolError(fmt.Errorf("yaml is required")), nil, nil
	}
	steps, err := flow.ParseStepsYAML(yaml)
	if err != nil {
		return toolError(err), nil, nil
	}
	if len(steps) != 1 {
		return toolError(fmt.Errorf("perform_step accepts exactly one step, got %d", len(steps))), nil, nil
	}
	result, err := devicectl.ExecuteStep(driver, steps[0])
	out := map[string]any{
		"success": err == nil,
		"step":    steps[0].Describe(),
	}
	if result != nil {
		out["message"] = result.Message
	}
	if err != nil {
		out["error"] = err.Error()
		return toolErrorMsg(out), out, nil
	}
	return nil, out, nil
}

type tapIn struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

func (s *Server) toolTap(_ context.Context, _ *mcp.CallToolRequest, in tapIn) (*mcp.CallToolResult, map[string]any, error) {
	driver, err := s.session.requireDriver()
	if err != nil {
		return toolError(err), nil, nil
	}
	x, y := devicectl.ScaleTapCoordinates(driver, in.X, in.Y)
	step := &flow.TapOnPointStep{
		BaseStep: flow.BaseStep{StepType: flow.StepTapOnPoint},
		X:        x,
		Y:        y,
	}
	result, err := devicectl.ExecuteStep(driver, step)
	out := map[string]any{"x": x, "y": y}
	if result != nil {
		out["message"] = result.Message
	}
	if err != nil {
		out["error"] = err.Error()
		return toolErrorMsg(out), out, nil
	}
	out["success"] = true
	return nil, out, nil
}

func (s *Server) toolDeviceAction(_ context.Context, _ *mcp.CallToolRequest, in devicectl.ActionRequest) (*mcp.CallToolResult, map[string]any, error) {
	driver, err := s.session.requireDriver()
	if err != nil {
		return toolError(err), nil, nil
	}
	req := in
	devicectl.ScaleSwipeCoords(driver, &req)
	step, err := devicectl.StepForAction(req)
	if err != nil {
		return toolError(err), nil, nil
	}
	result, execErr := devicectl.ExecuteStep(driver, step)
	out := map[string]any{"action": req.Action}
	if result != nil {
		out["message"] = result.Message
	}
	if execErr != nil {
		out["error"] = execErr.Error()
		return toolErrorMsg(out), out, nil
	}
	out["success"] = true
	return nil, out, nil
}

type runFlowIn struct {
	Flow           string `json:"flow" jsonschema:"Path to flow YAML file"`
	StartStepIndex int    `json:"startStepIndex,omitempty"`
}

type runFlowOut struct {
	Passed     bool   `json:"passed"`
	Status     string `json:"status"`
	ReportPath string `json:"reportPath,omitempty"`
	Error      string `json:"error,omitempty"`
}

func (s *Server) toolRunFlow(ctx context.Context, _ *mcp.CallToolRequest, in runFlowIn) (*mcp.CallToolResult, runFlowOut, error) {
	driver, err := s.session.requireDriver()
	if err != nil {
		return toolError(err), runFlowOut{}, nil
	}
	flowPath := strings.TrimSpace(in.Flow)
	if flowPath == "" {
		return toolError(fmt.Errorf("flow path is required")), runFlowOut{}, nil
	}
	if !filepath.IsAbs(flowPath) {
		flowPath = filepath.Join(s.cfg.RootDir, flowPath)
	}

	parsed, err := flow.ParseFile(flowPath)
	if err != nil {
		return toolError(err), runFlowOut{}, nil
	}
	startStepIndex := in.StartStepIndex
	if startStepIndex < 0 {
		startStepIndex = 0
	}
	if startStepIndex >= len(parsed.Steps) {
		return toolError(fmt.Errorf("startStepIndex %d out of range (flow has %d steps)", startStepIndex, len(parsed.Steps))), runFlowOut{}, nil
	}

	s.runMu.Lock()
	if s.runCancel != nil {
		s.runMu.Unlock()
		return toolError(fmt.Errorf("a flow is already running")), runFlowOut{}, nil
	}
	runCtx, cancel := context.WithCancel(ctx)
	s.runCancel = cancel
	s.runMu.Unlock()

	defer func() {
		s.runMu.Lock()
		s.runCancel = nil
		s.runMu.Unlock()
		cancel()
	}()

	outputDir := filepath.Join(s.cfg.RootDir, "reports", time.Now().Format("2006-01-02_15-04-05"))
	pi := driver.GetPlatformInfo()
	deviceInfo := report.Device{}
	appInfo := report.App{}
	if pi != nil {
		deviceInfo = report.Device{
			ID:          pi.DeviceID,
			Platform:    pi.Platform,
			Name:        pi.DeviceName,
			OSVersion:   pi.OSVersion,
			IsSimulator: pi.IsSimulator,
		}
		appInfo = report.App{ID: pi.AppID, Version: pi.AppVersion}
	}

	runner := executor.New(driver, executor.RunnerConfig{
		OutputDir:          outputDir,
		Artifacts:          executor.ArtifactOnFailure,
		Device:             deviceInfo,
		App:                appInfo,
		RunnerVersion:      s.cfg.Defaults.RunnerVersion,
		DriverName:         s.cfg.Defaults.Driver,
		Env:                s.cfg.Defaults.Env,
		WaitForIdleTimeout: s.cfg.Defaults.WaitForIdleTimeout,
		TypingFrequency:    s.cfg.Defaults.TypingFrequency,
		DeviceInfo:         &deviceInfo,
		StartStepIndex:     startStepIndex,
	})

	result, runErr := runner.Run(runCtx, []flow.Flow{*parsed})
	out := runFlowOut{
		ReportPath: filepath.Join(outputDir, "index.html"),
	}
	if runErr != nil {
		out.Passed = false
		out.Status = string(report.StatusFailed)
		out.Error = runErr.Error()
		return toolErrorMsg(out), out, nil
	}
	if result != nil {
		out.Status = string(result.Status)
		out.Passed = result.Status == report.StatusPassed
	}
	return nil, out, nil
}

func (s *Server) toolStopFlow(_ context.Context, _ *mcp.CallToolRequest, _ emptyIn) (*mcp.CallToolResult, map[string]string, error) {
	s.stopFlow()
	return nil, map[string]string{"status": "stopped"}, nil
}

func (s *Server) stopFlow() {
	s.runMu.Lock()
	cancel := s.runCancel
	s.runMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func toolError(err error) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}},
		IsError: true,
	}
}

func toolErrorMsg(v any) *mcp.CallToolResult {
	b, _ := json.Marshal(v)
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: string(b)}},
		IsError: true,
	}
}
