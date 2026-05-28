package cli

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/mohamedsoufellou/choreo/internal/studio"
	"github.com/mohamedsoufellou/choreo/pkg/core"
	"github.com/urfave/cli/v2"
)

var studioCommand = &cli.Command{
	Name:  "studio",
	Usage: "Launch the Choreo Studio web UI with live device mirror",
	Flags: append([]cli.Flag{
		&cli.StringFlag{
			Name:  "addr",
			Value: ":9080",
			Usage: "Listen address (defaults to 127.0.0.1 when host omitted)",
		},
		&cli.BoolFlag{
			Name:  "open",
			Value: true,
			Usage: "Open the studio in the default browser",
		},
		&cli.BoolFlag{
			Name:  "no-open",
			Usage: "Do not open the studio in the default browser",
		},
		&cli.BoolFlag{
			Name:  "gui",
			Usage: "Open Studio in a native window (preflight launcher). Requires a build with -tags gui.",
		},
	}, GlobalFlags...),
	Action: runStudio,
}

func runStudio(c *cli.Context) error {
	printBanner()

	runCfg, err := runConfigFromContext(c)
	if err != nil {
		return err
	}

	studioCfg := studioConfigFromRunConfig(runCfg)
	addr := c.String("addr")
	url := studioURL(addr)

	fmt.Printf("  Studio listening on %s\n", url)
	fmt.Println("  Press Ctrl+C to stop")
	fmt.Println()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// --gui path: run server in a goroutine, wait for it to be reachable, then
	// open a native window pointing at /launcher. The window blocks until the
	// user closes it; on close we cancel the server context and clean up.
	if c.Bool("gui") {
		if !guiAvailable() {
			return fmt.Errorf("--gui requested but this binary was built without the gui tag (run `make build-gui`)")
		}
		return runStudioGUI(ctx, stop, addr, url, studioCfg)
	}

	if c.Bool("open") && !c.Bool("no-open") {
		openBrowser(url)
	}

	return studio.Serve(ctx, addr, studio.Options{
		RootDir: mustGetwd(),
		Config:  studioCfg,
	})
}

// runStudioGUI starts the studio HTTP server in a background goroutine and
// opens a native window at url+/launcher once the server is reachable. The
// native window blocks the calling goroutine; closing it cancels the server.
func runStudioGUI(ctx context.Context, stop context.CancelFunc, addr, url string, studioCfg *studio.StudioConfig) error {
	serverErr := make(chan error, 1)
	go func() {
		serverErr <- studio.Serve(ctx, addr, studio.Options{
			RootDir: mustGetwd(),
			Config:  studioCfg,
		})
	}()

	// Wait up to 10s for the server to accept HTTP requests so the webview
	// doesn't load a blank "connection refused" page.
	if err := waitForStudioReady(ctx, url, 10*time.Second); err != nil {
		stop()
		<-serverErr
		return fmt.Errorf("studio did not become ready: %w", err)
	}

	windowErr := openGUIWindow(url+"/launcher", "Choreo Studio")
	stop() // user closed the window — tear down the server
	<-serverErr
	return windowErr
}

// waitForStudioReady polls /api/devices (cheap, always-on) until it returns 2xx
// or the timeout elapses.
func waitForStudioReady(ctx context.Context, url string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	client := &http.Client{Timeout: 500 * time.Millisecond}
	probe := url + "/api/devices"
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		resp, err := client.Get(probe)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode < 500 {
				return nil
			}
		}
		time.Sleep(150 * time.Millisecond)
	}
	return fmt.Errorf("timeout after %s", timeout)
}

func studioConfigFromRunConfig(runCfg *RunConfig) *studio.StudioConfig {
	return &studio.StudioConfig{
		Platform:           runCfg.Platform,
		Driver:             runCfg.Driver,
		AppiumURL:          runCfg.AppiumURL,
		TeamID:             runCfg.TeamID,
		WDABundleID:        runCfg.WDABundleID,
		AppFile:            runCfg.AppFile,
		Env:                runCfg.Env,
		WaitForIdleTimeout: runCfg.WaitForIdleTimeout,
		TypingFrequency:    runCfg.TypingFrequency,
		DriverStartTimeout: runCfg.DriverStartTimeout,
		BootTimeout:        runCfg.BootTimeout,
		NoAppInstall:       runCfg.NoAppInstall,
		NoDriverInstall:    runCfg.NoDriverInstall,
		RunnerVersion:      Version,
		CreateDriver: func(cfg *studio.StudioConfig, deviceID string) (core.Driver, func(), *core.PlatformInfo, error) {
			rc := runConfigFromStudio(cfg, deviceID)
			return BuildDriverForStudio(rc)
		},
		DeviceReport: BuildDeviceReport,
		AppReport:    BuildAppReport,
		ResolveDriver: func(cfg *studio.StudioConfig) string {
			return ResolveDriverName(runConfigFromStudio(cfg, ""), cfg.Platform)
		},
	}
}

func runConfigFromStudio(cfg *studio.StudioConfig, deviceID string) *RunConfig {
	rc := &RunConfig{
		Platform:           cfg.Platform,
		Driver:             cfg.Driver,
		AppiumURL:          cfg.AppiumURL,
		TeamID:             cfg.TeamID,
		WDABundleID:        cfg.WDABundleID,
		AppFile:            cfg.AppFile,
		Env:                cfg.Env,
		WaitForIdleTimeout: cfg.WaitForIdleTimeout,
		TypingFrequency:    cfg.TypingFrequency,
		DriverStartTimeout: cfg.DriverStartTimeout,
		BootTimeout:        cfg.BootTimeout,
		NoAppInstall:       cfg.NoAppInstall,
		NoDriverInstall:    cfg.NoDriverInstall,
	}
	if deviceID != "" {
		rc.Devices = []string{deviceID}
	}
	return rc
}

func studioURL(addr string) string {
	host := "127.0.0.1"
	port := "9080"
	if addr != "" {
		if addr[0] == ':' {
			port = addr[1:]
		} else {
			parts := splitHostPort(addr)
			if parts.host != "" {
				host = parts.host
			}
			if parts.port != "" {
				port = parts.port
			}
		}
	}
	return fmt.Sprintf("http://%s:%s", host, port)
}

type hostPort struct {
	host string
	port string
}

func splitHostPort(addr string) hostPort {
	for i := len(addr) - 1; i >= 0; i-- {
		if addr[i] == ':' {
			return hostPort{host: addr[:i], port: addr[i+1:]}
		}
	}
	return hostPort{host: addr}
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "linux":
		cmd = exec.Command("xdg-open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		return
	}
	_ = cmd.Start()
}

func mustGetwd() string {
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return wd
}

func runConfigFromContext(c *cli.Context) (*RunConfig, error) {
	cfg := &RunConfig{
		Platform:           c.String("platform"),
		Driver:             c.String("driver"),
		AppiumURL:          c.String("appium-url"),
		CapsFile:           c.String("caps"),
		Verbose:            c.Bool("verbose"),
		AppFile:            c.String("app-file"),
		TeamID:             c.String("team-id"),
		WDABundleID:        c.String("wda-bundle-id"),
		StartEmulator:      c.String("start-emulator"),
		StartSimulator:     c.String("start-simulator"),
		AutoStartEmulator:  c.Bool("auto-start-emulator"),
		ShutdownAfter:      c.Bool("shutdown-after"),
		BootTimeout:        c.Int("boot-timeout"),
		DriverStartTimeout: c.Int("driver-start-timeout"),
		NoAppInstall:       c.Bool("no-app-install"),
		NoDriverInstall:    c.Bool("no-driver-install"),
		Env:                parseEnvVars(c.StringSlice("env")),
	}
	if device := c.String("device"); device != "" {
		cfg.Devices = parseDevices(device)
	}
	if cfg.Driver == "" {
		cfg.Driver = "uiautomator2"
	}
	return cfg, nil
}
