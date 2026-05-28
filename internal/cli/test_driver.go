package cli

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"

	"github.com/mohamedsoufellou/choreo/pkg/cloud"
	"github.com/mohamedsoufellou/choreo/pkg/core"
	"github.com/mohamedsoufellou/choreo/pkg/device"
	appiumdriver "github.com/mohamedsoufellou/choreo/pkg/driver/appium"
	cdpdriver "github.com/mohamedsoufellou/choreo/pkg/driver/browser/cdp"
	"github.com/mohamedsoufellou/choreo/pkg/driver/mock"
	"github.com/mohamedsoufellou/choreo/pkg/executor"
	"github.com/mohamedsoufellou/choreo/pkg/logger"
)

func CreateDriver(cfg *RunConfig) (core.Driver, func(), error) {
	platform := strings.ToLower(cfg.Platform)
	driverType := strings.ToLower(cfg.Driver)

	// Mock driver for testing
	if platform == "mock" || driverType == "mock" {
		driver := mock.New(mock.Config{
			Platform: cfg.Platform,
			DeviceID: getFirstDevice(cfg),
		})
		return driver, func() {}, nil
	}

	switch platform {
	case "android", "":
		return CreateAndroidDriver(cfg)
	case "ios":
		return CreateIOSDriver(cfg)
	case "web":
		return CreateWebDriver(cfg)
	default:
		return nil, nil, fmt.Errorf("unsupported platform: %s", platform)
	}
}

// printSetupStep prints a setup step with spinner-style prefix

func printSetupStep(msg string) {
	fmt.Printf("  %s⏳%s %s\n", color(colorCyan), color(colorReset), msg)
}

// printSetupSuccess prints a success message for setup

func printSetupSuccess(msg string) {
	fmt.Printf("  %s✓%s %s\n", color(colorGreen), color(colorReset), msg)
}

// createAppiumDriver creates a driver that connects to an external Appium server.
// Uses capabilities from --caps file, with CLI flags taking precedence.

func createAppiumDriver(cfg *RunConfig) (core.Driver, func(), error) {
	printSetupStep(fmt.Sprintf("Connecting to Appium server: %s", cfg.AppiumURL))
	logger.Info("Creating Appium driver, server URL: %s", cfg.AppiumURL)

	// Start with capabilities from file (or empty map)
	caps := cfg.Capabilities
	if caps == nil {
		caps = make(map[string]interface{})
	}

	// CLI flags override caps file values
	deviceID := getFirstDevice(cfg)
	if cfg.Platform != "" {
		caps["platformName"] = cfg.Platform
	}
	if deviceID != "" {
		caps["appium:deviceName"] = deviceID
		caps["appium:udid"] = deviceID
	}
	if cfg.AppFile != "" {
		caps["appium:app"] = cfg.AppFile
	}

	// Set defaults if not provided
	if caps["platformName"] == nil {
		caps["platformName"] = "Android"
	}
	if caps["appium:automationName"] == nil {
		caps["appium:automationName"] = "UiAutomator2"
	}
	// Auto-grant permissions by default (user can override with false in caps file)
	if caps["appium:autoGrantPermissions"] == nil {
		caps["appium:autoGrantPermissions"] = true
	}

	// Add waitForIdleTimeout to capabilities for session creation
	// Priority: Flow config > CLI flag > Workspace config > Cap file > Default (5000ms)
	// (Flow config override is handled in flow_runner.go)
	// Using appium:settings capability to pass settings during session creation (saves one HTTP call)
	if caps["appium:settings"] == nil {
		caps["appium:settings"] = make(map[string]interface{})
	}
	if settings, ok := caps["appium:settings"].(map[string]interface{}); ok {
		settings["waitForIdleTimeout"] = cfg.WaitForIdleTimeout
	}

	printSetupStep("Creating Appium session...")
	logger.Info("Creating Appium session with capabilities: %v", caps)
	driver, err := appiumdriver.NewDriver(cfg.AppiumURL, caps)
	if err != nil {
		logger.Error("Failed to create Appium session: %v", err)
		return nil, nil, fmt.Errorf("create Appium session: %w", err)
	}
	info := driver.GetPlatformInfo()
	logger.Info("Appium session created successfully: %s", info.DeviceID)

	// Detect cloud provider and extract metadata
	if p := cloud.Detect(cfg.AppiumURL); p != nil {
		cfg.CloudProvider = p
		cfg.CloudMeta = make(map[string]string)
		p.ExtractMeta(driver.SessionID(), driver.SessionCaps(), cfg.CloudMeta)
		cfg.CloudMeta[cloud.MetaAppiumURL] = strings.TrimSpace(cfg.AppiumURL)
		logger.Info("Cloud provider detected: %s", p.Name())
	}

	// Print session details
	sessionDetail := fmt.Sprintf("Appium session created (session: %s", driver.SessionID())
	if info.DeviceName != "" {
		sessionDetail += fmt.Sprintf(", device: %s", info.DeviceName)
	}
	if info.OSVersion != "" {
		sessionDetail += fmt.Sprintf(", OS: %s %s", info.Platform, info.OSVersion)
	}
	sessionDetail += ")"
	printSetupSuccess(sessionDetail)

	// Cleanup function
	cleanup := func() {
		if err := driver.Close(); err != nil {
			logger.Debug("failed to close driver during cleanup: %v", err)
		}
	}

	return driver, cleanup, nil
}

// runCommand runs a command and returns stdout.

func runCommand(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// isPortInUse checks if a TCP port is already bound on localhost.
// Used to detect if another choreo instance is using the same device.

func isPortInUse(port uint16) bool {
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return true // port in use
	}
	if err := ln.Close(); err != nil {
		logger.Debug("failed to close listener: %v", err)
	}
	return false
}

// checkDeviceAvailable checks if a device is available and not in use.
// Returns error if device is busy or not found.

func isSocketInUse(socketPath string) bool {
	if socketPath == "" {
		return false
	}

	// Check if socket file exists
	if _, err := os.Stat(socketPath); os.IsNotExist(err) {
		return false
	}

	// Check if the owning process is still alive via PID file
	return device.IsOwnerAlive(socketPath)
}

// autoDetectDevicesFn is the device-discovery function used by
// determineExecutionMode. Tests override it to make discovery hermetic.

func createDeviceWorkers(cfg *RunConfig, deviceIDs []string, platform string) ([]executor.DeviceWorker, error) {
	var workers []executor.DeviceWorker
	var cleanups []func()

	cleanupAll := func() {
		for _, cleanup := range cleanups {
			cleanup()
		}
	}

	for i, deviceID := range deviceIDs {
		printSetupStep(fmt.Sprintf("[Device %d/%d] Connecting to %s...", i+1, len(deviceIDs), deviceID))

		deviceCfg := *cfg
		deviceCfg.Devices = []string{deviceID}

		var driver core.Driver
		var cleanup func()
		var err error

		if platform == "ios" {
			deviceCfg.Platform = "ios"
			driver, cleanup, err = CreateIOSDriver(&deviceCfg)
		} else {
			deviceCfg.Platform = "android"
			driver, cleanup, err = CreateAndroidDriver(&deviceCfg)
		}

		if err != nil {
			cleanupAll()
			return nil, fmt.Errorf("failed to create driver for device %s: %w", deviceID, err)
		}

		workers = append(workers, executor.DeviceWorker{
			ID:       i,
			DeviceID: deviceID,
			Driver:   driver,
			Cleanup:  cleanup,
		})
		cleanups = append(cleanups, cleanup)
	}

	return workers, nil
}

// createBrowserWorkers creates N browser driver workers for parallel web execution.
// Each worker gets its own browser process with a separate profile for full isolation.

func createBrowserWorkers(cfg *RunConfig, count int) ([]executor.DeviceWorker, error) {
	// Ensure browser binary is downloaded once before launching N workers
	if err := cdpdriver.EnsureBrowser(cdpdriver.Config{Browser: cfg.Browser}); err != nil {
		return nil, fmt.Errorf("failed to ensure browser binary: %w", err)
	}

	var workers []executor.DeviceWorker
	var cleanups []func()

	cleanupAll := func() {
		for _, cleanup := range cleanups {
			cleanup()
		}
	}

	for i := 0; i < count; i++ {
		workerID := fmt.Sprintf("browser-%d", i+1)
		printSetupStep(fmt.Sprintf("[%s] Launching browser...", workerID))

		driver, cleanup, err := CreateWebDriver(cfg)
		if err != nil {
			cleanupAll()
			return nil, fmt.Errorf("failed to launch %s: %w", workerID, err)
		}

		workers = append(workers, executor.DeviceWorker{
			ID:       i,
			DeviceID: workerID,
			Driver:   driver,
			Cleanup:  cleanup,
		})
		cleanups = append(cleanups, cleanup)
	}

	return workers, nil
}

// appiumWorkerMeta holds per-worker cloud provider state for Appium parallel execution.

type appiumWorkerMeta struct {
	provider cloud.Provider
	meta     map[string]string
}

// createAppiumWorkers creates N Appium session workers against the same server URL.
// Each session is independent — the Appium server (local or cloud) allocates devices.

func createAppiumWorkers(cfg *RunConfig, count int) ([]executor.DeviceWorker, []appiumWorkerMeta, error) {
	var workers []executor.DeviceWorker
	var cloudMetas []appiumWorkerMeta
	var cleanups []func()

	cleanupAll := func() {
		for _, cleanup := range cleanups {
			cleanup()
		}
	}

	// Preserve the caller's Devices so we can swap in per-worker UDIDs and
	// restore them at the end. When the user supplies len(Devices) >= count,
	// we round-robin so each Appium session targets a distinct device. When
	// fewer devices are configured (e.g. cloud mode where Appium picks), every
	// session runs against the same caps.
	originalDevices := cfg.Devices

	for i := 0; i < count; i++ {
		workerID := fmt.Sprintf("appium-%d", i+1)
		printSetupStep(fmt.Sprintf("[%s] Creating Appium session...", workerID))

		if len(originalDevices) >= count {
			cfg.Devices = []string{originalDevices[i]}
		} else {
			cfg.Devices = originalDevices
		}

		driver, cleanup, err := createAppiumDriver(cfg)
		if err != nil {
			cfg.Devices = originalDevices
			logger.Warn("Failed to create session for %s: %v", workerID, err)
			cleanupAll()
			return nil, nil, fmt.Errorf("failed to create %s: %w", workerID, err)
		}

		// Extract session ID for parallel output
		var sessionID string
		if appDrv, ok := driver.(*appiumdriver.Driver); ok {
			sessionID = appDrv.SessionID()
		}

		// Capture per-worker cloud metadata (each session = separate cloud job).
		// Bound the closures below to *this* iteration's provider/meta.
		workerProvider := cfg.CloudProvider
		workerMeta := cfg.CloudMeta
		workerName := workerID

		var onFlowStart func(flowIdx, totalFlows int, name, file string)
		var onFlowEnd func(name string, passed bool, durationMs int64, errMsg string)
		if workerProvider != nil {
			onFlowStart = func(flowIdx, totalFlows int, name, file string) {
				if err := workerProvider.OnFlowStart(workerMeta, flowIdx, totalFlows, name, file); err != nil {
					logger.Warn("[%s] %s OnFlowStart failed: %v", workerName, workerProvider.Name(), err)
				}
			}
			onFlowEnd = func(name string, passed bool, durationMs int64, errMsg string) {
				fr := &cloud.FlowResult{
					Name:     name,
					Passed:   passed,
					Duration: durationMs,
					Error:    errMsg,
				}
				if err := workerProvider.OnFlowEnd(workerMeta, fr); err != nil {
					logger.Warn("[%s] %s OnFlowEnd failed: %v", workerName, workerProvider.Name(), err)
				}
			}
		}

		workers = append(workers, executor.DeviceWorker{
			ID:          i,
			DeviceID:    workerID,
			SessionID:   sessionID,
			Driver:      driver,
			Cleanup:     cleanup,
			OnFlowStart: onFlowStart,
			OnFlowEnd:   onFlowEnd,
		})
		cleanups = append(cleanups, cleanup)

		cloudMetas = append(cloudMetas, appiumWorkerMeta{
			provider: workerProvider,
			meta:     workerMeta,
		})
		// Reset for next worker so createAppiumDriver detects fresh
		cfg.CloudProvider = nil
		cfg.CloudMeta = nil
	}

	cfg.Devices = originalDevices

	return workers, cloudMetas, nil
}

// createParallelRunner builds the parallel runner with config.

func createParallelRunner(cfg *RunConfig, workers []executor.DeviceWorker, platform string) *executor.ParallelRunner {
	driverName := resolveDriverName(cfg, platform)

	firstDriver := workers[0].Driver
	deviceInfo := buildDeviceReport(firstDriver)
	deviceInfo.Name = fmt.Sprintf("%d devices", len(workers))
	runnerConfig := executor.RunnerConfig{
		OutputDir:          cfg.OutputDir,
		Parallelism:        0,
		Artifacts:          executor.ArtifactOnFailure,
		Device:             deviceInfo,
		App:                buildAppReport(firstDriver),
		RunnerVersion:      Version,
		DriverName:         driverName,
		Env:                cfg.Env,
		WaitForIdleTimeout: cfg.WaitForIdleTimeout,
		TypingFrequency:    cfg.TypingFrequency,
		// Callbacks will be set per-worker in parallel.go with device info
	}

	return executor.NewParallelRunner(workers, runnerConfig)
}
