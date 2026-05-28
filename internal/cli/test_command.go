package cli

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/mohamedsoufellou/choreo/pkg/config"
	"github.com/urfave/cli/v2"
)

var testSpecificFlags = []cli.Flag{
	// Configuration
	&cli.StringFlag{
		Name:  "config",
		Usage: "Path to workspace config.yaml",
	},

	// Environment variables
	&cli.StringSliceFlag{
		Name:    "env",
		Aliases: []string{"e"},
		Usage:   "Environment variables (KEY=VALUE)",
	},
	&cli.StringFlag{
		Name:    "env-file",
		Usage:   "Path to .env file (KEY=VALUE per line, # comments, single/double quoting)",
		EnvVars: []string{"MAESTRO_ENV_FILE"},
	},

	// Tag filtering
	&cli.StringSliceFlag{
		Name:  "include-tags",
		Usage: "Only include flows with these tags",
	},
	&cli.StringSliceFlag{
		Name:  "exclude-tags",
		Usage: "Exclude flows with these tags",
	},

	// Output directory
	&cli.StringFlag{
		Name:  "output",
		Usage: "Output directory for reports (default: ./reports)",
	},
	&cli.BoolFlag{
		Name:  "flatten",
		Usage: "Don't create timestamp subfolder (requires --output)",
	},

	// Parallelization
	&cli.IntFlag{
		Name:  "parallel",
		Usage: "Run tests in parallel on N devices (auto-selects available devices)",
	},

	// Execution modes
	&cli.BoolFlag{
		Name:    "continuous",
		Aliases: []string{"c"},
		Usage:   "Enable continuous mode for single flow",
	},

	// Web options
	&cli.BoolFlag{
		Name:  "headed",
		Usage: "Show browser window (web only, default is headless)",
	},
	&cli.StringFlag{
		Name:    "browser",
		Usage:   "Browser to use: chrome, chromium, or path to binary (web only)",
		EnvVars: []string{"MAESTRO_BROWSER"},
	},
	&cli.StringFlag{
		Name:    "user-data-dir",
		Usage:   "Chrome user-data-dir for a persistent profile across runs (web only). Cookies / localStorage / extensions are reused.",
		EnvVars: []string{"MAESTRO_USER_DATA_DIR"},
	},

	// Driver settings
	&cli.IntFlag{
		Name:    "wait-for-idle-timeout",
		Usage:   "Wait for device idle in ms (0 = disabled, default 200)",
		Value:   200,
		EnvVars: []string{"MAESTRO_WAIT_FOR_IDLE_TIMEOUT"},
	},
	&cli.IntFlag{
		Name:    "typing-frequency",
		Usage:   "WDA typing speed in keys/sec (default 30). Lower values help React Native apps.",
		Value:   30,
		EnvVars: []string{"MAESTRO_TYPING_FREQUENCY"},
	},
	&cli.BoolFlag{
		Name:  "no-flutter-fallback",
		Usage: "Disable automatic Flutter VM Service fallback",
	},

	// Emulator management flags (start-emulator, auto-start-emulator,
	// shutdown-after, boot-timeout) are global flags defined in cli.go.
}

func testMergedFlags() []cli.Flag {
	out := make([]cli.Flag, 0, len(GlobalFlags)+len(testSpecificFlags))
	out = append(out, GlobalFlags...)
	out = append(out, testSpecificFlags...)
	return out
}

var testCommand = &cli.Command{
	Name:      "test",
	Usage:     "Run Maestro flows on a device",
	ArgsUsage: "<flow-file-or-folder>...",
	Description: `Run one or more Maestro flow files on a connected device.

Reports are generated in the output directory:
  - Default: ./reports/<timestamp>/
  - With --output: <output>/<timestamp>/
  - With --output and --flatten: <output>/ (no timestamp subfolder)

Examples:
 Basic usage
  choreo test flow.yaml
  choreo test flows/
  choreo test login.yaml checkout.yaml

  # Flags may appear before or after flow paths:
  choreo test docs/sample-flow.yaml --platform ios

  # With environment variables
  choreo test -e USER=test -e PASS=secret flows/

  # With tag filtering
  choreo test --include-tags smoke flows/

  # With Appium and capabilities file
  choreo --driver appium --caps caps.json test flow.yaml

  # With cloud provider (BrowserStack/SauceLabs/LambdaTest/TestingBot)
  choreo --driver appium --appium-url "https://hub.provider.com/wd/hub" --caps cloud.json test flow.yaml

  # Custom output directory
  choreo test --output ./my-reports --flatten flows/`,
	Flags:  testMergedFlags(),
	Action: runTest,
}

// parseDevices parses the --device flag value into a slice of device UDIDs.
// Returns nil if no devices specified (triggers auto-detection later).

func runTest(c *cli.Context) error {
	if c.NArg() < 1 {
		return fmt.Errorf("at least one flow file or folder is required")
	}

	// Print banner at start
	printBanner()

	// Check for updates in background (prints at end)
	startUpdateCheck()

	// Helper to get flag value from current or parent context
	// When run as subcommand, global flags are in parent context
	getString := func(name string) string {
		if c.IsSet(name) {
			return c.String(name)
		}
		if c.Lineage()[1] != nil {
			return c.Lineage()[1].String(name)
		}
		return c.String(name)
	}
	getInt := func(name string) int {
		if c.IsSet(name) {
			return c.Int(name)
		}
		if c.Lineage()[1] != nil {
			return c.Lineage()[1].Int(name)
		}
		return c.Int(name)
	}
	getBool := func(name string) bool {
		if c.IsSet(name) {
			return c.Bool(name)
		}
		if c.Lineage()[1] != nil {
			return c.Lineage()[1].Bool(name)
		}
		return c.Bool(name)
	}
	getStringSlice := func(name string) []string {
		if c.IsSet(name) {
			return c.StringSlice(name)
		}
		if c.Lineage()[1] != nil {
			return c.Lineage()[1].StringSlice(name)
		}
		return c.StringSlice(name)
	}

	// Parse environment variables
	env := parseEnvVars(getStringSlice("env"))

	// Resolve output directory
	outputDir, err := resolveOutputDir(getString("output"), getBool("flatten"))
	if err != nil {
		return err
	}

	// Load Appium capabilities if provided
	capsFile := getString("caps")
	var caps map[string]interface{}
	if capsFile != "" {
		var err error
		caps, err = loadCapabilities(capsFile)
		if err != nil {
			return err
		}
	}

	// Load workspace config if provided
	var workspaceConfig *config.Config
	configPath := getString("config")
	if configPath != "" {
		var err error
		workspaceConfig, err = config.Load(configPath)
		if err != nil {
			return fmt.Errorf("failed to load config: %w", err)
		}
	}

	// Load --env-file if specified. Values from the file slot between the
	// workspace config (lowest precedence) and -e CLI flags (highest).
	var envFileVars map[string]string
	if envFilePath := getString("env-file"); envFilePath != "" {
		var err error
		envFileVars, err = ParseEnvFile(envFilePath)
		if err != nil {
			return fmt.Errorf("env-file: %w", err)
		}
	}

	// Merge env variables. Precedence (lowest → highest):
	//   workspace config Env  <  --env-file values  <  -e CLI flag values
	mergedEnv := make(map[string]string)
	if workspaceConfig != nil {
		for k, v := range workspaceConfig.Env {
			mergedEnv[k] = v
		}
	}
	for k, v := range envFileVars {
		mergedEnv[k] = v // --env-file overrides workspace config
	}
	for k, v := range env {
		mergedEnv[k] = v // -e CLI overrides --env-file and workspace config
	}

	// Get appId from workspace config or will be extracted from flows later
	appID := ""
	if workspaceConfig != nil && workspaceConfig.AppID != "" {
		appID = workspaceConfig.AppID
	}

	// Build run configuration
	cfg := &RunConfig{
		FlowPaths:          c.Args().Slice(),
		ConfigPath:         configPath,
		Env:                mergedEnv,
		IncludeTags:        getStringSlice("include-tags"),
		ExcludeTags:        getStringSlice("exclude-tags"),
		OutputDir:          outputDir,
		Parallel:           getInt("parallel"),
		Continuous:         getBool("continuous"),
		Headed:             getBool("headed"),
		Browser:            getString("browser"),
		UserDataDir:        getString("user-data-dir"),
		Platform:           getString("platform"),
		Devices:            parseDevices(getString("device")),
		Verbose:            getBool("verbose"),
		AppFile:            getString("app-file"),
		AppID:              appID,
		Driver:             getString("driver"),
		AppiumURL:          getString("appium-url"),
		CapsFile:           capsFile,
		Capabilities:       caps,
		WaitForIdleTimeout: getInt("wait-for-idle-timeout"),
		TypingFrequency:    getInt("typing-frequency"),
		TeamID:             getString("team-id"),
		WDABundleID:        getString("wda-bundle-id"),
		StartEmulator:      getString("start-emulator"),
		StartSimulator:     getString("start-simulator"),
		AutoStartEmulator:  getBool("auto-start-emulator"),
		ShutdownAfter:      getBool("shutdown-after"),
		BootTimeout:        getInt("boot-timeout"),
		DriverStartTimeout: getInt("driver-start-timeout"),
		NoAppInstall:       getBool("no-app-install"),
		NoDriverInstall:    getBool("no-driver-install"),
		NoFlutterFallback:  getBool("no-flutter-fallback"),
	}

	// Apply waitForIdleTimeout with priority:
	// Flow config > CLI flag > Workspace config > Cap file > Default (5000ms)
	// (Flow config is handled in flow_runner.go)
	if !c.IsSet("wait-for-idle-timeout") {
		// CLI not explicitly set, check other sources
		if workspaceConfig != nil && workspaceConfig.WaitForIdleTimeout != 0 {
			// Use workspace config
			cfg.WaitForIdleTimeout = workspaceConfig.WaitForIdleTimeout
		} else if caps != nil {
			// Check caps file for waitForIdleTimeout
			if val, ok := caps["appium:waitForIdleTimeout"].(float64); ok {
				cfg.WaitForIdleTimeout = int(val)
			} else if val, ok := caps["waitForIdleTimeout"].(float64); ok {
				cfg.WaitForIdleTimeout = int(val)
			}
			// else: keep default 200ms from CLI flag
		}
	}

	return executeTest(cfg)
}

// resolveOutputDir determines the output directory based on flags.
// - No --output: ./reports/<timestamp>/
// - --output given: <output>/<timestamp>/
// - --output + --flatten: <output>/ (error if --output not given)

func resolveOutputDir(output string, flatten bool) (string, error) {
	if flatten && output == "" {
		return "", fmt.Errorf("--flatten requires --output to be specified")
	}

	baseDir := output
	if baseDir == "" {
		baseDir = "./reports"
	}

	if flatten {
		return filepath.Clean(baseDir), nil
	}

	// Create timestamp-based subfolder
	timestamp := time.Now().Format("2006-01-02_15-04-05")
	return filepath.Join(baseDir, timestamp), nil
}
