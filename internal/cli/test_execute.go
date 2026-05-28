package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/mohamedsoufellou/choreo/pkg/cloud"
	"github.com/mohamedsoufellou/choreo/pkg/core"
	"github.com/mohamedsoufellou/choreo/pkg/device"
	"github.com/mohamedsoufellou/choreo/pkg/emulator"
	"github.com/mohamedsoufellou/choreo/pkg/executor"
	"github.com/mohamedsoufellou/choreo/pkg/flow"
	"github.com/mohamedsoufellou/choreo/pkg/logger"
	"github.com/mohamedsoufellou/choreo/pkg/report"
	"github.com/mohamedsoufellou/choreo/pkg/simulator"
	"github.com/mohamedsoufellou/choreo/pkg/validator"
	"github.com/urfave/cli/v2"
)

func executeTest(cfg *RunConfig) error {
	// 1. Create output directory
	if err := os.MkdirAll(cfg.OutputDir, 0o755); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	// 2. Initialize logging
	logPath := filepath.Join(cfg.OutputDir, "choreo.log")
	if err := logger.Init(logPath); err != nil {
		fmt.Printf("Warning: Failed to initialize logger: %v\n", err)
	}
	defer logger.Close()

	logger.Info("=== Test execution started ===")
	logger.Info("Output directory: %s", cfg.OutputDir)
	logger.Info("Platform: %s", cfg.Platform)
	logger.Info("Driver: %s", cfg.Driver)

	// 2.5. Initialize device lifecycle managers
	emulatorMgr := emulator.NewManager()
	simulatorMgr := simulator.NewManager()

	// Ensure emulators/simulators are cleaned up on normal exit
	defer func() {
		if cfg.ShutdownAfter {
			logger.Info("Shutting down devices started by choreo...")
			if err := emulatorMgr.ShutdownAll(); err != nil {
				logger.Error("Failed to shutdown emulators: %v", err)
			}
			if err := simulatorMgr.ShutdownAll(); err != nil {
				logger.Error("Failed to shutdown simulators: %v", err)
			}
		}
	}()

	// Handle SIGINT/SIGTERM to clean up on Ctrl+C or kill
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-sigCh
		logger.Info("Received signal %v, cleaning up...", sig)
		fmt.Fprintf(os.Stderr, "\nReceived %v, cleaning up...\n", sig)

		// Clean up driver resources (socket, adb forward, session)
		cleanupMu.Lock()
		fn := activeCleanup
		cleanupMu.Unlock()
		if fn != nil {
			fn()
		}

		if cfg.ShutdownAfter {
			if err := emulatorMgr.ShutdownAll(); err != nil {
				logger.Error("Failed to shutdown emulators on signal: %v", err)
			}
			if err := simulatorMgr.ShutdownAll(); err != nil {
				logger.Error("Failed to shutdown simulators on signal: %v", err)
			}
		}
		os.Exit(1)
	}()
	defer signal.Stop(sigCh)

	// 3. Validate and parse flows
	flows, err := validateAndParseFlows(cfg)
	if err != nil {
		logger.Error("Flow validation failed: %v", err)
		return err
	}
	logger.Info("Validated %d flow(s)", len(flows))

	// Warn about unsupported selector fields for the target platform
	if cfg.Platform != "" {
		warnUnsupportedSelectors(flows, cfg.Platform)
	}

	// Pre-checks for iOS with direct WDA driver (not Appium).
	// Appium handles everything via capabilities — no --app-file or --team-id needed.
	if strings.EqualFold(cfg.Platform, "ios") && cfg.Driver != "appium" {
		// team-id is only required for real devices, not simulators.
		isSimTarget := cfg.StartSimulator != "" ||
			(len(cfg.Devices) > 0 && isIOSSimulator(cfg.Devices[0])) ||
			(len(cfg.Devices) == 0 && hasBootedSimulator())
		if cfg.TeamID == "" && !isSimTarget {
			return fmt.Errorf("iOS with WDA driver requires --team-id for code signing (real devices only)\n" +
				"Usage: choreo --platform ios --team-id <APPLE_TEAM_ID> test <flow-files>\n" +
				"Note: --team-id is not required for simulators")
		}
		// clearState on iOS uninstalls + reinstalls. On real devices the host
		// can't reach the installed .app bundle, so --app-file is mandatory.
		// On simulators the runner auto-discovers the installed bundle via
		// `simctl get_app_container` and stages a copy before uninstall, so
		// --app-file is optional (matches Maestro CLI's behavior).
		if cfg.AppFile == "" && !isSimTarget && flowsUseClearState(flows) {
			return fmt.Errorf("clearState on real iOS devices requires --app-file — " +
				"the installed bundle isn't reachable from the host. On simulators no flag is needed.\n" +
				"Usage: choreo --app-file <path-to-ipa-or-app> --platform ios test <flow-files>")
		}

		// Advisory only: surface Flutter debug-build pitfall before the run
		// starts. Standalone debug builds crash and produce a port-forward
		// flood — easy to misread as a choreo bug.
		warnIfFlutterDebugBuild(cfg.AppFile)
	}

	// Extract appId/url from first flow if not in config
	if cfg.AppID == "" && len(flows) > 0 {
		cfg.AppID = flows[0].Config.EffectiveAppID()
	}

	// 3.5. Handle device startup (emulator or simulator, if requested)
	if err := handleDeviceStartup(cfg, emulatorMgr, simulatorMgr); err != nil {
		logger.Error("Device startup failed: %v", err)
		return err
	}

	// 4. Determine execution mode and devices
	needsParallel, deviceIDs, err := determineExecutionMode(cfg, emulatorMgr, simulatorMgr)
	if err != nil {
		logger.Error("Failed to determine execution mode: %v", err)
		return err
	}

	if needsParallel {
		logger.Info("Parallel execution mode: %d devices: %v", len(deviceIDs), deviceIDs)
	} else {
		logger.Info("Single device execution mode")
	}

	// 5. Execute flows
	logger.Info("Starting flow execution (parallel: %v, devices: %v)", needsParallel, deviceIDs)
	result, err := executeFlowsWithMode(cfg, flows, needsParallel, deviceIDs)
	if err != nil {
		logger.Error("Flow execution failed: %v", err)
		return err
	}
	logger.Info("Flow execution completed: %d passed, %d failed, %d skipped",
		result.PassedFlows, result.FailedFlows, result.SkippedFlows)

	// 6. Print unified output (works for both single and parallel)
	if err := printUnifiedOutput(cfg.OutputDir, result); err != nil {
		fmt.Printf("Warning: Failed to print unified output: %v\n", err)
		// Fallback to basic summary
		printSummary(result)
	}

	// 7. Generate and display reports
	logger.Info("Generating reports...")
	fmt.Println()
	fmt.Printf("  %s✓ Tests completed. Generating reports...%s\n", color(colorGreen), color(colorReset))
	fmt.Println()

	htmlPath := filepath.Join(cfg.OutputDir, "report.html")
	jsonPath := filepath.Join(cfg.OutputDir, "report.json")
	junitPath := filepath.Join(cfg.OutputDir, "junit-report.xml")

	htmlGenerated := true
	if err := report.GenerateHTML(cfg.OutputDir, report.HTMLConfig{
		OutputPath: htmlPath,
		Title:      "Test Report",
	}); err != nil {
		htmlGenerated = false
		fmt.Printf("  %s⚠%s Warning: failed to generate HTML report: %v\n", color(colorYellow), color(colorReset), err)
	}

	junitGenerated := true
	if err := report.GenerateJUnit(cfg.OutputDir); err != nil {
		junitGenerated = false
		fmt.Printf("  %s⚠%s Warning: failed to generate JUnit report: %v\n", color(colorYellow), color(colorReset), err)
	}

	allurePath := filepath.Join(cfg.OutputDir, "allure-results")
	allureGenerated := true
	if err := report.GenerateAllure(cfg.OutputDir); err != nil {
		allureGenerated = false
		fmt.Printf("  %s⚠%s Warning: failed to generate Allure report: %v\n", color(colorYellow), color(colorReset), err)
	}

	// Report result to cloud provider (if detected)
	if cfg.CloudProvider != nil {
		cloudResult := &cloud.TestResult{
			Passed:      result.Status == report.StatusPassed,
			Total:       result.TotalFlows,
			PassedCount: result.PassedFlows,
			FailedCount: result.FailedFlows,
			Duration:    result.Duration,
			OutputDir:   cfg.OutputDir,
		}
		for _, f := range result.FlowResults {
			cloudResult.Flows = append(cloudResult.Flows, cloud.FlowResult{
				Name:     f.Name,
				File:     f.SourceFile,
				Passed:   f.Status == report.StatusPassed,
				Duration: f.Duration,
				Error:    f.Error,
			})
		}
		if err := cfg.CloudProvider.ReportResult(cfg.AppiumURL, cfg.CloudMeta, cloudResult); err != nil {
			logger.Warn("%s result reporting failed: %v", cfg.CloudProvider.Name(), err)
		} else {
			logger.Info("%s job updated: passed=%v", cfg.CloudProvider.Name(), cloudResult.Passed)
		}
	}

	// Display reports section as a directory tree
	fmt.Printf("  %sReports:%s %s\n", color(colorBold), color(colorReset), cfg.OutputDir)
	fmt.Printf("    ├── report.json\n")
	if htmlGenerated {
		fmt.Printf("    ├── report.html\n")
	}
	if junitGenerated {
		fmt.Printf("    ├── junit-report.xml\n")
	}
	if allureGenerated {
		fmt.Printf("    └── allure-results/\n")
	}
	fmt.Println()
	fmt.Println("  Paths:")
	if htmlGenerated {
		fmt.Printf("    HTML:   %s\n", htmlPath)
	}
	fmt.Printf("    JSON:   %s\n", jsonPath)
	if junitGenerated {
		fmt.Printf("    JUnit:  %s\n", junitPath)
	}
	if allureGenerated {
		fmt.Printf("    Allure: %s\n", allurePath)
	}

	// 7. Print update notice if available
	printUpdateNotice()

	// 8. Print footer
	printFooter()

	// Exit with code 1 if any flows failed (summary already printed)
	if result.Status != report.StatusPassed {
		return cli.Exit("", 1)
	}

	return nil
}

// validateAndParseFlows validates and parses all flow files.

func validateAndParseFlows(cfg *RunConfig) ([]flow.Flow, error) {
	v := validator.New(cfg.IncludeTags, cfg.ExcludeTags)
	var allTestCases []string
	var allErrors []error

	for _, path := range cfg.FlowPaths {
		result := v.Validate(path)
		allTestCases = append(allTestCases, result.TestCases...)
		allErrors = append(allErrors, result.Errors...)
	}

	if len(allErrors) > 0 {
		fmt.Fprintf(os.Stderr, "Validation errors:\n")
		for _, err := range allErrors {
			fmt.Fprintf(os.Stderr, "  - %v\n", err)
		}
		return nil, fmt.Errorf("validation failed with %d error(s)", len(allErrors))
	}

	if len(allTestCases) == 0 {
		return nil, fmt.Errorf("no test flows found")
	}

	fmt.Printf("\n%sSetup%s\n", color(colorBold), color(colorReset))
	fmt.Println(strings.Repeat("─", 40))
	printSetupSuccess(fmt.Sprintf("Found %d test flow(s)", len(allTestCases)))

	var flows []flow.Flow
	for _, path := range allTestCases {
		f, err := flow.ParseFile(path)
		if err != nil {
			return nil, fmt.Errorf("failed to parse %s: %w", path, err)
		}
		flows = append(flows, *f)
	}

	return flows, nil
}

// warnUnsupportedSelectors walks all steps in all flows, checks each selector
// against the target platform's supported set, and prints warnings for any
// unsupported fields. Deduplicates so each field is warned about only once.

func executeFlowsWithMode(cfg *RunConfig, flows []flow.Flow, needsParallel bool, deviceIDs []string) (*executor.RunResult, error) {
	driverType := strings.ToLower(cfg.Driver)

	if driverType == "appium" {
		count := cfg.Parallel
		if count <= 1 {
			return executeAppiumSingleSession(cfg, flows)
		}
		// Don't create more sessions than flows
		if count > len(flows) {
			fmt.Printf("  %s⚠%s --parallel %d but only %d flow(s), using %d session(s)\n",
				color(colorYellow), color(colorReset), count, len(flows), len(flows))
			count = len(flows)
		}
		return executeAppiumParallel(cfg, count, flows)
	}

	if needsParallel {
		return executeParallel(cfg, deviceIDs, flows)
	}

	return executeSingleDevice(cfg, flows)
}

// executeSingleDevice runs flows on a single device.

func executeSingleDevice(cfg *RunConfig, flows []flow.Flow) (*executor.RunResult, error) {
	logger.Info("Creating driver for single device execution")
	driver, cleanup, err := CreateDriver(cfg)
	if err != nil {
		logger.Error("Failed to create driver: %v", err)
		// Surface NoDevicesError directly so the helpful message isn't buried
		var noDevErr *device.NoDevicesError
		if errors.As(err, &noDevErr) {
			return nil, noDevErr
		}
		return nil, fmt.Errorf("failed to create driver: %w", err)
	}
	cleanupMu.Lock()
	activeCleanup = cleanup
	cleanupMu.Unlock()
	defer func() {
		cleanup()
		cleanupMu.Lock()
		activeCleanup = nil
		cleanupMu.Unlock()
	}()

	logger.Info("Driver created: %s on %s", driver.GetPlatformInfo().Platform, driver.GetPlatformInfo().DeviceName)

	driverName := resolveDriverName(cfg, cfg.Platform)
	deviceInfo := buildDeviceReport(driver)

	runner := executor.New(driver, executor.RunnerConfig{
		OutputDir:          cfg.OutputDir,
		Parallelism:        0,
		Artifacts:          executor.ArtifactOnFailure,
		Device:             deviceInfo,
		App:                buildAppReport(driver),
		RunnerVersion:      Version,
		DriverName:         driverName,
		Env:                cfg.Env,
		WaitForIdleTimeout: cfg.WaitForIdleTimeout,
		TypingFrequency:    cfg.TypingFrequency,
		DeviceInfo:         &deviceInfo,
		OnFlowStart:        onFlowStartWithCloud(cfg),
		OnStepComplete:     onStepComplete,
		OnNestedStep:       onNestedStep,
		OnNestedFlowStart:  onNestedFlowStart,
		OnFlowEnd:          onFlowEndWithCloud(cfg),
	})

	notifyCloudRunStart(cfg, len(flows))
	return runner.Run(context.Background(), flows)
}

// ExecuteFlowWithDriver runs a single flow using an existing driver.
// Use this for library usage when you want to reuse the same session across multiple flows.
// Provides full output: console progress, JSON report, and screenshots on failure.
//
// Example usage:
//
//	driver, cleanup, _ := cli.CreateDriver(cfg)
//	defer cleanup()
//
//	for flowPath := range getFlows() {
//	    f, _ := flow.ParseFile(flowPath)
//	    cfg.OutputDir = "./reports/" + f.Name
//	    result, _ := cli.ExecuteFlowWithDriver(driver, cfg, *f)
//	}

func ExecuteFlowWithDriver(driver core.Driver, cfg *RunConfig, f flow.Flow) (*executor.RunResult, error) {
	driverName := resolveDriverName(cfg, cfg.Platform)
	deviceInfo := buildDeviceReport(driver)

	runner := executor.New(driver, executor.RunnerConfig{
		OutputDir:          cfg.OutputDir,
		Parallelism:        0,
		Artifacts:          executor.ArtifactOnFailure,
		Device:             deviceInfo,
		App:                buildAppReport(driver),
		RunnerVersion:      Version,
		DriverName:         driverName,
		Env:                cfg.Env,
		WaitForIdleTimeout: cfg.WaitForIdleTimeout,
		TypingFrequency:    cfg.TypingFrequency,
		DeviceInfo:         &deviceInfo,
		OnFlowStart:        onFlowStartWithCloud(cfg),
		OnStepComplete:     onStepComplete,
		OnNestedStep:       onNestedStep,
		OnNestedFlowStart:  onNestedFlowStart,
		OnFlowEnd:          onFlowEndWithCloud(cfg),
	})

	notifyCloudRunStart(cfg, 1)
	return runner.Run(context.Background(), []flow.Flow{f})
}

// ANSI color codes

func notifyCloudRunStart(cfg *RunConfig, totalFlows int) {
	if cfg.CloudProvider == nil {
		return
	}
	if err := cfg.CloudProvider.OnRunStart(cfg.CloudMeta, totalFlows); err != nil {
		logger.Warn("%s OnRunStart failed: %v", cfg.CloudProvider.Name(), err)
	}
}

// onFlowStartWithCloud returns a flow-start callback that logs console progress
// and fires CloudProvider.OnFlowStart when a cloud provider is configured.

func onFlowStartWithCloud(cfg *RunConfig) func(flowIdx, totalFlows int, name, file string) {
	return func(flowIdx, totalFlows int, name, file string) {
		onFlowStart(flowIdx, totalFlows, name, file)
		if cfg.CloudProvider == nil {
			return
		}
		if err := cfg.CloudProvider.OnFlowStart(cfg.CloudMeta, flowIdx, totalFlows, name, file); err != nil {
			logger.Warn("%s OnFlowStart failed: %v", cfg.CloudProvider.Name(), err)
		}
	}
}

// onFlowEndWithCloud returns a flow-end callback that logs console progress
// and fires CloudProvider.OnFlowEnd when a cloud provider is configured.

func onFlowEndWithCloud(cfg *RunConfig) func(name string, passed bool, durationMs int64, errMsg string) {
	return func(name string, passed bool, durationMs int64, errMsg string) {
		onFlowEnd(name, passed, durationMs, errMsg)
		if cfg.CloudProvider == nil {
			return
		}
		fr := &cloud.FlowResult{
			Name:     name,
			Passed:   passed,
			Duration: durationMs,
			Error:    errMsg,
		}
		if err := cfg.CloudProvider.OnFlowEnd(cfg.CloudMeta, fr); err != nil {
			logger.Warn("%s OnFlowEnd failed: %v", cfg.CloudProvider.Name(), err)
		}
	}
}

func executeAppiumSingleSession(cfg *RunConfig, flows []flow.Flow) (*executor.RunResult, error) {
	driver, cleanup, err := createAppiumDriver(cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create Appium driver: %w", err)
	}
	cleanupMu.Lock()
	activeCleanup = cleanup
	cleanupMu.Unlock()
	defer func() {
		cleanup()
		cleanupMu.Lock()
		activeCleanup = nil
		cleanupMu.Unlock()
	}()

	deviceInfo := buildDeviceReport(driver)

	runner := executor.New(driver, executor.RunnerConfig{
		OutputDir:          cfg.OutputDir,
		Parallelism:        0,
		Artifacts:          executor.ArtifactOnFailure,
		Device:             deviceInfo,
		App:                buildAppReport(driver),
		RunnerVersion:      Version,
		DriverName:         "appium",
		Env:                cfg.Env,
		WaitForIdleTimeout: cfg.WaitForIdleTimeout,
		TypingFrequency:    cfg.TypingFrequency,
		DeviceInfo:         &deviceInfo,
		OnFlowStart:        onFlowStartWithCloud(cfg),
		OnStepComplete:     onStepComplete,
		OnNestedStep:       onNestedStep,
		OnNestedFlowStart:  onNestedFlowStart,
		OnFlowEnd:          onFlowEndWithCloud(cfg),
	})

	notifyCloudRunStart(cfg, len(flows))
	return runner.Run(context.Background(), flows)
}

// executeAppiumParallel runs flows across N Appium sessions in parallel.
// Each session hits the same Appium URL — the server allocates devices.

func executeAppiumParallel(cfg *RunConfig, count int, flows []flow.Flow) (*executor.RunResult, error) {
	workers, cloudMetas, err := createAppiumWorkers(cfg, count)
	if err != nil {
		return nil, fmt.Errorf("failed to create Appium workers: %w", err)
	}

	// Register all worker cleanups for signal handler
	allCleanup := func() {
		for _, w := range workers {
			w.Cleanup()
		}
	}
	cleanupMu.Lock()
	activeCleanup = allCleanup
	cleanupMu.Unlock()
	defer func() {
		cleanupMu.Lock()
		activeCleanup = nil
		cleanupMu.Unlock()
	}()

	platform := strings.ToLower(cfg.Platform)
	if platform == "" {
		platform = "android"
	}

	parallelRunner := createParallelRunner(cfg, workers, platform)
	result, err := parallelRunner.Run(context.Background(), flows)
	if err != nil {
		return nil, err
	}

	// Report to cloud providers per-worker (each session = separate cloud job).
	// Each worker filters down to only the flows it actually ran, so the cloud
	// dashboard's job page reflects that worker's slice of the run rather than
	// the run-wide totals.
	for i, cm := range cloudMetas {
		if cm.provider == nil {
			continue
		}
		workerSessionID := workers[i].SessionID

		var workerFlows []cloud.FlowResult
		var passedCount, failedCount int
		var durationMs int64
		for _, f := range result.FlowResults {
			if f.SessionID != workerSessionID {
				continue
			}
			workerFlows = append(workerFlows, cloud.FlowResult{
				Name:     f.Name,
				File:     f.SourceFile,
				Passed:   f.Status == report.StatusPassed,
				Duration: f.Duration,
				Error:    f.Error,
			})
			durationMs += f.Duration
			switch f.Status {
			case report.StatusPassed:
				passedCount++
			case report.StatusFailed:
				failedCount++
			}
		}
		cloudResult := &cloud.TestResult{
			Passed:      failedCount == 0 && len(workerFlows) > 0,
			Total:       len(workerFlows),
			PassedCount: passedCount,
			FailedCount: failedCount,
			Duration:    durationMs,
			OutputDir:   cfg.OutputDir,
			Flows:       workerFlows,
		}
		if err := cm.provider.ReportResult(cfg.AppiumURL, cm.meta, cloudResult); err != nil {
			logger.Warn("[appium-%d] %s result reporting failed: %v", i+1, cm.provider.Name(), err)
		} else {
			logger.Info("[appium-%d] %s job updated: passed=%v (flows=%d)", i+1, cm.provider.Name(), cloudResult.Passed, len(workerFlows))
		}
	}

	return result, nil
}

// CreateDriver creates the appropriate driver for the platform.
// Returns the driver, a cleanup function, and any error.
// Exported for library use - call once, reuse across multiple flows.

func executeParallel(cfg *RunConfig, deviceIDs []string, flows []flow.Flow) (*executor.RunResult, error) {
	if len(deviceIDs) == 0 {
		return nil, fmt.Errorf("no devices available for parallel execution")
	}

	platform := strings.ToLower(cfg.Platform)
	if platform == "" {
		platform = "android"
	}

	// 1. Validate devices (skip for web — no physical devices)
	if platform != "web" {
		if err := validateDevicesAvailable(deviceIDs, platform); err != nil {
			return nil, err
		}
	}

	// 2. Create workers
	var workers []executor.DeviceWorker
	var err error
	if platform == "web" {
		workers, err = createBrowserWorkers(cfg, len(deviceIDs))
	} else {
		workers, err = createDeviceWorkers(cfg, deviceIDs, platform)
	}
	if err != nil {
		return nil, err
	}

	// Register all worker cleanups for signal handler
	allCleanup := func() {
		for _, w := range workers {
			w.Cleanup()
		}
	}
	cleanupMu.Lock()
	activeCleanup = allCleanup
	cleanupMu.Unlock()
	defer func() {
		cleanupMu.Lock()
		activeCleanup = nil
		cleanupMu.Unlock()
	}()

	// 3. Run parallel
	parallelRunner := createParallelRunner(cfg, workers, platform)
	return parallelRunner.Run(context.Background(), flows)
}

// validateDevicesAvailable checks all devices before starting initialization.
