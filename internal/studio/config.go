package studio

import (
	"github.com/mohamedsoufellou/choreo/pkg/core"
	"github.com/mohamedsoufellou/choreo/pkg/report"
)

// StudioConfig holds settings and hooks for attach/run operations.
type StudioConfig struct {
	Platform           string
	Driver             string
	AppiumURL          string
	TeamID             string
	WDABundleID        string
	AppFile            string
	Env                map[string]string
	WaitForIdleTimeout int
	TypingFrequency    int
	DriverStartTimeout int
	BootTimeout        int
	NoAppInstall       bool
	NoDriverInstall    bool
	RunnerVersion      string

	CreateDriver  func(cfg *StudioConfig, deviceID string) (core.Driver, func(), *core.PlatformInfo, error)
	DeviceReport  func(driver core.Driver) report.Device
	AppReport     func(driver core.Driver) report.App
	ResolveDriver func(cfg *StudioConfig) string
}
