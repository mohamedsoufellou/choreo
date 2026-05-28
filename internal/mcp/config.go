package mcp

import "github.com/mohamedsoufellou/choreo/pkg/core"

// AttachDefaults holds default driver/platform settings from CLI flags.
type AttachDefaults struct {
	Platform           string
	Driver             string
	AppFile            string
	AppiumURL          string
	TeamID             string
	WDABundleID        string
	Env                map[string]string
	WaitForIdleTimeout int
	TypingFrequency    int
	DriverStartTimeout int
	BootTimeout        int
	NoAppInstall       bool
	NoDriverInstall    bool
	RunnerVersion      string
}

// DriverFactory creates a driver for the given device ID and optional overrides.
type DriverFactory func(deviceID, platform, driver, appFile string) (core.Driver, func(), *core.PlatformInfo, error)

// Config configures the MCP server.
type Config struct {
	RootDir          string
	Defaults         AttachDefaults
	AutoAttachDevice string
	CreateDriver     DriverFactory
}
