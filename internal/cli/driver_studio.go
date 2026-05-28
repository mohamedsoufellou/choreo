package cli

import (
	"github.com/mohamedsoufellou/choreo/pkg/core"
	"github.com/mohamedsoufellou/choreo/pkg/report"
)

// BuildDriverForStudio creates a driver for the studio UI using the same
// setup path as choreo test.
func BuildDriverForStudio(cfg *RunConfig) (core.Driver, func(), *core.PlatformInfo, error) {
	driver, cleanup, err := CreateDriver(cfg)
	if err != nil {
		return nil, nil, nil, err
	}
	info := driver.GetPlatformInfo()
	return driver, cleanup, info, nil
}

// BuildDeviceReport exports buildDeviceReport for studio report generation.
func BuildDeviceReport(driver core.Driver) report.Device {
	return buildDeviceReport(driver)
}

// BuildAppReport exports buildAppReport for studio report generation.
func BuildAppReport(driver core.Driver) report.App {
	return buildAppReport(driver)
}

// ResolveDriverName exports resolveDriverName for studio report generation.
func ResolveDriverName(cfg *RunConfig, platform string) string {
	return resolveDriverName(cfg, platform)
}
