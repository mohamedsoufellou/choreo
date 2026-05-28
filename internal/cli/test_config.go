package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/mohamedsoufellou/choreo/pkg/cloud"
	"github.com/mohamedsoufellou/choreo/pkg/config"
	"github.com/mohamedsoufellou/choreo/pkg/core"
	"github.com/mohamedsoufellou/choreo/pkg/report"
)

func parseDevices(deviceFlag string) []string {
	if deviceFlag != "" {
		// Split comma-separated devices
		devices := strings.Split(deviceFlag, ",")
		for i, d := range devices {
			devices[i] = strings.TrimSpace(d)
		}
		return devices
	}

	// --parallel without --device means auto-detect
	// Return nil to trigger auto-detection in executeTest
	return nil
}

// buildDeviceReport creates a report.Device from driver platform info.

func buildDeviceReport(driver core.Driver) report.Device {
	pi := driver.GetPlatformInfo()
	return report.Device{
		ID:          pi.DeviceID,
		Platform:    pi.Platform,
		Name:        pi.DeviceName,
		OSVersion:   pi.OSVersion,
		IsSimulator: pi.IsSimulator,
	}
}

// buildAppReport creates a report.App from driver platform info.

func buildAppReport(driver core.Driver) report.App {
	pi := driver.GetPlatformInfo()
	return report.App{
		ID:      pi.AppID,
		Version: pi.AppVersion,
	}
}

// resolveDriverName returns the driver name for reports based on config and platform.

func resolveDriverName(cfg *RunConfig, platform string) string {
	driverName := strings.ToLower(cfg.Driver)
	switch strings.ToLower(platform) {
	case "web":
		if driverName == "" {
			driverName = "cdp"
		}
	case "ios":
		if driverName == "" || driverName == "uiautomator2" {
			driverName = "wda"
		}
	case "mock":
		driverName = "mock"
	default: // android or empty
		if driverName == "" || driverName == "uiautomator2" {
			driverName = "uiautomator2"
		}
	}
	return driverName
}

// bootTimeout returns the configured emulator boot timeout, defaulting to 180 seconds.

func bootTimeout(cfg *RunConfig) time.Duration {
	timeout := time.Duration(cfg.BootTimeout) * time.Second
	if timeout == 0 {
		timeout = 180 * time.Second
	}
	return timeout
}

// handleEmulatorStartup starts Android emulators if requested via CLI flags.
// Handles two cases:
// 1. --start-emulator: Explicitly start a specific AVD
// 2. --auto-start-emulator: Start an emulator if no devices are found

type RunConfig struct {
	// Paths
	FlowPaths  []string
	ConfigPath string

	// Environment
	Env map[string]string

	// Filtering
	IncludeTags []string
	ExcludeTags []string

	// Output
	OutputDir string // Final resolved output directory

	// Parallelization
	Parallel int // Number of devices to use (0 = single device mode)

	// Execution
	Continuous  bool
	Headed      bool   // Show browser window (web only, default is headless)
	Browser     string // chrome, chromium, or path to binary (web only)
	UserDataDir string // Persistent Chrome profile directory (web only)

	// Device
	Platform string
	Devices  []string // Device UDIDs (can be comma-separated or multiple from --parallel)
	Verbose  bool
	AppFile  string // App binary to install before testing
	AppID    string // App bundle ID or package name

	// Driver
	Driver       string                 // uiautomator2, appium
	AppiumURL    string                 // Appium server URL
	CapsFile     string                 // Appium capabilities JSON file path
	Capabilities map[string]interface{} // Parsed Appium capabilities

	// Driver settings
	WaitForIdleTimeout int    // Wait for device idle in ms (0 = disabled, default 200)
	TypingFrequency    int    // WDA typing frequency in keys/sec (0 = use WDA default of 60)
	TeamID             string // Apple Development Team ID for WDA code signing
	WDABundleID        string // Custom WDA bundle identifier

	// Emulator/Simulator management
	StartEmulator     string // AVD name to start (e.g., Pixel_7_API_33)
	StartSimulator    string // iOS simulator name/UDID to start (e.g., "iPhone 15 Pro")
	AutoStartEmulator bool   // Auto-start an emulator/simulator if no devices found
	ShutdownAfter     bool   // Shutdown emulators/simulators started by choreo after tests
	BootTimeout       int    // Device boot timeout in seconds

	// Driver start
	DriverStartTimeout int // Override driver start timeout in seconds (0 = use driver default — 30s Android, 90s iOS WDA)

	// Install control
	NoAppInstall    bool // Skip app installation
	NoDriverInstall bool // Skip driver installation

	// Flutter
	NoFlutterFallback bool // Disable automatic Flutter VM Service fallback

	// Cloud provider (detected from AppiumURL, nil if not a cloud provider)
	CloudProvider cloud.Provider
	CloudMeta     map[string]string
}

func parseEnvVars(envs []string) map[string]string {
	result := make(map[string]string)
	for _, e := range envs {
		parts := strings.SplitN(e, "=", 2)
		if len(parts) == 2 {
			result[parts[0]] = parts[1]
		}
	}
	return result
}

// loadCapabilities loads Appium capabilities from a JSON file.

func loadCapabilities(capsFile string) (map[string]interface{}, error) {
	data, err := os.ReadFile(capsFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read caps file: %w", err)
	}

	var caps map[string]interface{}
	if err := json.Unmarshal(data, &caps); err != nil {
		return nil, fmt.Errorf("failed to parse caps JSON: %w", err)
	}
	return caps, nil
}

// executeAppiumSingleSession runs all flows using a single Appium session.
// clearState is handled in-session via terminate + pm clear (same as UIA2).

func getFirstDevice(cfg *RunConfig) string {
	if len(cfg.Devices) > 0 {
		return cfg.Devices[0]
	}
	return ""
}

// getDriversDir returns the absolute path to the drivers subdirectory.
// Uses CHOREO_HOME / MAESTRO_RUNNER_HOME resolution (env var → binary parent → cwd).

func getDriversDir(platform string) (string, error) {
	driversPath := config.GetDriversDir(platform)
	if _, err := os.Stat(driversPath); os.IsNotExist(err) {
		return "", fmt.Errorf("drivers directory not found: %s\n"+
			"  Choreo home: %s\n"+
			"  Hint: set %s (preferred) or %s (legacy), or place drivers/ under the Choreo home directory",
			driversPath, config.GetHome(), config.EnvChoreoHome, config.EnvLegacyHome)
	}
	return driversPath, nil
}

// isSocketInUse checks if a Unix socket is actively owned by a running process.
// Uses PID file to distinguish a live owner from a stale socket left by a crashed process.
