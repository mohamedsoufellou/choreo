package cli

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/mohamedsoufellou/choreo/internal/mcp"
	"github.com/mohamedsoufellou/choreo/pkg/core"
	"github.com/urfave/cli/v2"
)

var mcpCommand = &cli.Command{
	Name:   "mcp",
	Usage:  "Run the Choreo MCP server (stdio) for LLM emulator control",
	Flags:  GlobalFlags,
	Action: runMCP,
}

func runMCP(c *cli.Context) error {
	runCfg, err := runConfigFromContext(c)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return mcp.Run(ctx, mcp.Config{
		RootDir:          mustGetwd(),
		AutoAttachDevice: getFirstDevice(runCfg),
		Defaults: mcp.AttachDefaults{
			Platform:           runCfg.Platform,
			Driver:             runCfg.Driver,
			AppFile:            runCfg.AppFile,
			AppiumURL:          runCfg.AppiumURL,
			TeamID:             runCfg.TeamID,
			WDABundleID:        runCfg.WDABundleID,
			Env:                runCfg.Env,
			WaitForIdleTimeout: runCfg.WaitForIdleTimeout,
			TypingFrequency:    runCfg.TypingFrequency,
			DriverStartTimeout: runCfg.DriverStartTimeout,
			BootTimeout:        runCfg.BootTimeout,
			NoAppInstall:       runCfg.NoAppInstall,
			NoDriverInstall:    runCfg.NoDriverInstall,
			RunnerVersion:      Version,
		},
		CreateDriver: func(deviceID, platform, driverName, appFile string) (core.Driver, func(), *core.PlatformInfo, error) {
			rc := &RunConfig{
				Platform:           platform,
				Driver:             driverName,
				AppFile:            appFile,
				AppiumURL:          runCfg.AppiumURL,
				TeamID:             runCfg.TeamID,
				WDABundleID:        runCfg.WDABundleID,
				Env:                runCfg.Env,
				WaitForIdleTimeout: runCfg.WaitForIdleTimeout,
				TypingFrequency:    runCfg.TypingFrequency,
				DriverStartTimeout: runCfg.DriverStartTimeout,
				BootTimeout:        runCfg.BootTimeout,
				NoAppInstall:       runCfg.NoAppInstall,
				NoDriverInstall:    runCfg.NoDriverInstall,
				Devices:            []string{deviceID},
			}
			if rc.Platform == "" {
				rc.Platform = runCfg.Platform
			}
			if rc.Driver == "" {
				rc.Driver = runCfg.Driver
			}
			if rc.AppFile == "" {
				rc.AppFile = runCfg.AppFile
			}
			return BuildDriverForStudio(rc)
		},
	})
}
