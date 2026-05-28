package cli

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/mohamedsoufellou/choreo/pkg/device"
	wdadriver "github.com/mohamedsoufellou/choreo/pkg/driver/wda"
	"github.com/mohamedsoufellou/choreo/pkg/emulator"
	"github.com/mohamedsoufellou/choreo/pkg/flow"
	"github.com/mohamedsoufellou/choreo/pkg/logger"
	"github.com/mohamedsoufellou/choreo/pkg/simulator"
)

func handleEmulatorStartup(cfg *RunConfig, mgr *emulator.Manager) error {
	// Only handle Android emulators
	if cfg.Platform != "" && cfg.Platform != "android" {
		return nil
	}

	timeout := bootTimeout(cfg)

	// Case 1: Explicit --start-emulator flag
	if cfg.StartEmulator != "" {
		fmt.Printf("  %s⏳ Starting emulator: %s%s\n", color(colorCyan), cfg.StartEmulator, color(colorReset))
		logger.Info("Starting emulator: %s (timeout: %v)", cfg.StartEmulator, timeout)

		serial, err := mgr.Start(cfg.StartEmulator, timeout)
		if err != nil {
			return fmt.Errorf("failed to start emulator %s: %w", cfg.StartEmulator, err)
		}

		fmt.Printf("  %s✓ Emulator started: %s%s\n", color(colorGreen), serial, color(colorReset))
		logger.Info("Emulator started successfully: %s", serial)

		// Add to device list if not already specified
		if len(cfg.Devices) == 0 {
			cfg.Devices = []string{serial}
			logger.Info("Added emulator to device list: %s", serial)
		}

		return nil
	}

	// Case 2: Auto-start if --auto-start-emulator and no devices
	// Skip if --parallel is set — determineExecutionMode handles parallel emulator starts
	if cfg.AutoStartEmulator && cfg.Parallel <= 0 {
		// Check if we already have devices
		devices, _ := device.ListDevices()
		if len(devices) > 0 {
			logger.Info("Devices already available, skipping auto-start")
			return nil
		}

		// No devices found - start an emulator
		logger.Info("No devices found, auto-starting emulator...")
		fmt.Printf("  %s⏳ No devices found, auto-starting emulator...%s\n", color(colorCyan), color(colorReset))

		// Find first available AVD
		avds, err := emulator.ListAVDs()
		if err != nil {
			return fmt.Errorf("failed to list AVDs: %w", err)
		}
		if len(avds) == 0 {
			return fmt.Errorf("no devices and no AVDs available; create an AVD with: avdmanager create avd")
		}

		// Start the first AVD
		avdName := avds[0].Name
		logger.Info("Starting AVD: %s", avdName)
		fmt.Printf("  %s⏳ Starting AVD: %s%s\n", color(colorCyan), avdName, color(colorReset))

		serial, err := mgr.Start(avdName, timeout)
		if err != nil {
			return fmt.Errorf("failed to auto-start emulator %s: %w", avdName, err)
		}

		fmt.Printf("  %s✓ Emulator started: %s%s\n", color(colorGreen), serial, color(colorReset))
		logger.Info("Emulator auto-started successfully: %s", serial)

		// Add to device list
		cfg.Devices = []string{serial}
		logger.Info("Added auto-started emulator to device list: %s", serial)
	}

	return nil
}

// handleDeviceStartup routes to the appropriate platform startup handler.
// Also catches mismatched flags (e.g., --start-emulator with --platform ios).

func handleDeviceStartup(cfg *RunConfig, emulatorMgr *emulator.Manager, simulatorMgr *simulator.Manager) error {
	platform := strings.ToLower(cfg.Platform)

	// Web platform doesn't need device startup
	if platform == "web" {
		return nil
	}

	// Catch mismatched flags and suggest the right one
	if platform == "ios" && cfg.StartEmulator != "" {
		return fmt.Errorf("--start-emulator is for Android, but --platform is ios\n\n" +
			"For iOS, use:\n" +
			"  --start-simulator <name>     Start an iOS simulator (e.g., \"iPhone 15 Pro\")\n" +
			"  --auto-start-emulator        Auto-start a simulator if none found\n\n" +
			"Tip: If you're coming from Maestro CLI (start-device), use:\n" +
			"  --start-simulator for iOS, --start-emulator for Android")
	}
	if (platform == "android" || platform == "") && cfg.StartSimulator != "" {
		return fmt.Errorf("--start-simulator is for iOS, but --platform is %s\n\n"+
			"For Android, use:\n"+
			"  --start-emulator <avd>       Start an Android emulator (e.g., Pixel_7_API_33)\n"+
			"  --auto-start-emulator        Auto-start an emulator if none found\n\n"+
			"Tip: If you're coming from Maestro CLI (start-device), use:\n"+
			"  --start-simulator for iOS, --start-emulator for Android", platform)
	}

	// iOS simulator startup
	if platform == "ios" || cfg.StartSimulator != "" {
		return handleSimulatorStartup(cfg, simulatorMgr)
	}

	// Android emulator startup (existing logic)
	return handleEmulatorStartup(cfg, emulatorMgr)
}

// handleSimulatorStartup starts iOS simulators if requested via CLI flags.
// Handles two cases:
// 1. --start-simulator: Explicitly start a named or UDID simulator
// 2. --auto-start-emulator with --platform ios: Start a simulator if none booted

func handleSimulatorStartup(cfg *RunConfig, mgr *simulator.Manager) error {
	timeout := bootTimeout(cfg)

	// Case 1: Explicit --start-simulator flag
	if cfg.StartSimulator != "" {
		fmt.Printf("  %s⏳ Starting simulator: %s%s\n", color(colorCyan), cfg.StartSimulator, color(colorReset))
		logger.Info("Starting simulator: %s (timeout: %v)", cfg.StartSimulator, timeout)

		udid, err := mgr.StartByName(cfg.StartSimulator, timeout)
		if err != nil {
			return fmt.Errorf("failed to start simulator %s: %w", cfg.StartSimulator, err)
		}

		fmt.Printf("  %s✓ Simulator started: %s%s\n", color(colorGreen), udid, color(colorReset))
		logger.Info("Simulator started successfully: %s", udid)

		if len(cfg.Devices) == 0 {
			cfg.Devices = []string{udid}
			logger.Info("Added simulator to device list: %s", udid)
		}

		return nil
	}

	// Case 2: Auto-start if --auto-start-emulator and platform is iOS
	// Skip if --parallel is set — determineExecutionMode handles parallel starts
	if cfg.AutoStartEmulator && cfg.Parallel <= 0 {
		// Check if we already have a booted simulator
		udid, _ := findBootedSimulator()
		if udid != "" {
			logger.Info("Simulator already booted, skipping auto-start")
			return nil
		}

		// No booted simulators — find an iOS one to start
		logger.Info("No booted iOS simulators found, auto-starting...")
		fmt.Printf("  %s⏳ No iOS simulators found, auto-starting...%s\n", color(colorCyan), color(colorReset))

		shutdownSims, err := simulator.ListShutdownIOSSimulators()
		if err == nil && len(shutdownSims) > 0 {
			// Boot an existing shutdown simulator
			target := shutdownSims[0]
			logger.Info("Starting simulator: %s (%s)", target.Name, target.UDID)
			fmt.Printf("  %s⏳ Starting simulator: %s%s\n", color(colorCyan), target.Name, color(colorReset))

			udid, err = mgr.Start(target.UDID, timeout)
			if err != nil {
				return fmt.Errorf("failed to auto-start simulator %s: %w", target.Name, err)
			}
		} else {
			// No shutdown simulators available — create a new one
			logger.Info("No shutdown iOS simulators, creating a new one...")

			iosRuntime, err := simulator.LatestIOSRuntime()
			if err != nil {
				return fmt.Errorf("no iOS simulators available and cannot create one: %w", err)
			}

			deviceType := iosRuntime.DeviceTypes[0]
			simName := "choreo-1"
			fmt.Printf("  %s⏳ Creating simulator: %s (iOS %s)%s\n", color(colorCyan), simName, iosRuntime.Version, color(colorReset))

			udid, err = mgr.CreateAndStart(simName, deviceType, iosRuntime.Identifier, timeout)
			if err != nil {
				return fmt.Errorf("failed to create simulator: %w", err)
			}
		}

		fmt.Printf("  %s✓ Simulator started: %s%s\n", color(colorGreen), udid, color(colorReset))
		logger.Info("Simulator auto-started successfully: %s", udid)

		cfg.Devices = []string{udid}
		logger.Info("Added auto-started simulator to device list: %s", udid)
	}

	return nil
}

// RunConfig holds the complete test run configuration.

func warnUnsupportedSelectors(flows []flow.Flow, platform string) {
	warned := make(map[string]bool)
	var warnings []string

	for _, f := range flows {
		for _, step := range f.Steps {
			selectors := flow.ExtractSelectors(step)
			for _, sel := range selectors {
				unsupported := flow.CheckUnsupportedFields(sel, platform)
				for _, field := range unsupported {
					key := field + "+" + platform
					if !warned[key] {
						warned[key] = true
						warnings = append(warnings,
							fmt.Sprintf("  %s\u26a0%s  %q is not supported on %s — will be ignored (%s)",
								color(colorYellow), color(colorReset), field, platform, f.SourcePath))
					}
				}
			}
		}
	}

	if len(warnings) > 0 {
		fmt.Println()
		for _, w := range warnings {
			fmt.Println(w)
		}
		fmt.Println()
	}
}

// flowsUseClearState checks if any flow uses clearState (standalone or via launchApp).

func flowsUseClearState(flows []flow.Flow) bool {
	for _, f := range flows {
		for _, step := range f.Steps {
			switch s := step.(type) {
			case *flow.ClearStateStep:
				return true
			case *flow.LaunchAppStep:
				if s.ClearState {
					return true
				}
			}
		}
		// Also check onFlowStart hooks
		for _, step := range f.Config.OnFlowStart {
			switch s := step.(type) {
			case *flow.ClearStateStep:
				return true
			case *flow.LaunchAppStep:
				if s.ClearState {
					return true
				}
			}
		}
	}
	return false
}

// determineExecutionMode decides whether to run in parallel and which devices to use.
// If --parallel N is specified with --auto-start-emulator, this will start additional
// emulators to reach N total devices.

func determineExecutionMode(cfg *RunConfig, emulatorMgr *emulator.Manager, simulatorMgr *simulator.Manager) (needsParallel bool, deviceIDs []string, err error) {
	// Web platform: no device management needed, but support --parallel N
	if strings.ToLower(cfg.Platform) == "web" {
		if cfg.Parallel > 0 {
			ids := make([]string, cfg.Parallel)
			for i := range ids {
				ids[i] = fmt.Sprintf("browser-%d", i+1)
			}
			return true, ids, nil
		}
		return false, nil, nil
	}

	// Appium driver: no local device management, server allocates devices
	if strings.ToLower(cfg.Driver) == "appium" {
		if cfg.Parallel > 1 {
			ids := make([]string, cfg.Parallel)
			for i := range ids {
				ids[i] = fmt.Sprintf("appium-%d", i+1)
			}
			return true, ids, nil
		}
		return false, nil, nil
	}

	needsParallel = cfg.Parallel > 0 || len(cfg.Devices) > 1

	if needsParallel {
		if len(cfg.Devices) > 0 {
			deviceIDs = cfg.Devices
		} else if cfg.Parallel > 0 {
			// Try to auto-detect existing available devices (not in use)
			existingDevices, detectErr := autoDetectDevicesFn(cfg.Platform, cfg.Parallel)
			if detectErr != nil && !cfg.AutoStartEmulator {
				// No devices and auto-start disabled - show helpful error
				return false, nil, buildParallelDeviceError(cfg, 0)
			}

			// Start with existing devices (may be fewer than requested)
			if len(existingDevices) > 0 {
				deviceIDs = existingDevices
				logger.Info("Found %d available booted device(s)", len(deviceIDs))
			}

			// Check if we need more devices
			needed := cfg.Parallel - len(deviceIDs)
			if needed > 0 && cfg.AutoStartEmulator && (cfg.Platform == "" || cfg.Platform == "android") {
				logger.Info("Need %d more devices for --parallel %d, starting emulators...", needed, cfg.Parallel)

				// List available AVDs and filter out those already running
				avds, err := emulator.ListAVDs()
				if err != nil {
					return false, nil, fmt.Errorf("failed to list AVDs: %w", err)
				}
				// Filter out AVDs whose emulators are already running —
				// same AVD cannot run twice (lock conflict).
				runningNames := emulator.RunningAVDNames()
				var stoppedAVDs []emulator.AVDInfo
				for _, avd := range avds {
					if !runningNames[avd.Name] {
						stoppedAVDs = append(stoppedAVDs, avd)
					}
				}
				avds = stoppedAVDs
				if len(avds) == 0 {
					return false, nil, fmt.Errorf("need %d more device(s) but no stopped AVDs available\n"+
						"All %d AVD(s) are already running (%d available, %d in use).\n"+
						"Hint: create more AVDs with: avdmanager create avd",
						needed, len(runningNames), len(deviceIDs), len(runningNames)-len(deviceIDs))
				}
				if len(avds) < needed {
					fmt.Println()
					return false, nil, buildNotEnoughAVDsError(cfg, len(deviceIDs), avds)
				}

				// Now we know we have enough AVDs -- print progress
				fmt.Printf("  %s⏳ Starting %d emulator(s) for parallel execution...%s\n", color(colorCyan), needed, color(colorReset))

				// Start emulators sequentially to avoid port conflicts.
				timeout := bootTimeout(cfg)

				for i := 0; i < needed; i++ {
					avdName := avds[i].Name
					logger.Info("Starting emulator %d/%d: %s", i+1, needed, avdName)
					fmt.Printf("  %s⏳ Starting emulator %d/%d: %s%s\n", color(colorCyan), i+1, needed, avdName, color(colorReset))

					serial, err := emulatorMgr.Start(avdName, timeout)
					if err != nil {
						// Clean up already-started emulators before returning
						logger.Error("Emulator %s failed, cleaning up %d already-started emulator(s)", avdName, i)
						if shutdownErr := emulatorMgr.ShutdownAll(); shutdownErr != nil {
							logger.Error("Failed to cleanup emulators after partial start: %v", shutdownErr)
						}
						return false, nil, fmt.Errorf("failed to start emulator %s: %w", avdName, err)
					}

					deviceIDs = append(deviceIDs, serial)
					logger.Info("Emulator started: %s (%d/%d)", serial, i+1, needed)
					fmt.Printf("  %s✓ Emulator started: %s%s\n", color(colorGreen), serial, color(colorReset))
				}
			} else if needed > 0 && cfg.AutoStartEmulator && cfg.Platform == "ios" {
				// iOS simulator parallel startup
				logger.Info("Need %d more iOS simulators for --parallel %d", needed, cfg.Parallel)
				timeout := bootTimeout(cfg)

				// Phase 1: Boot existing shutdown iOS simulators
				shutdownSims, err := simulator.ListShutdownIOSSimulators()
				if err != nil {
					return false, nil, fmt.Errorf("failed to list simulators: %w", err)
				}

				bootable := len(shutdownSims)
				if bootable > needed {
					bootable = needed
				}

				if bootable > 0 {
					fmt.Printf("  %s⏳ Starting %d existing simulator(s)...%s\n", color(colorCyan), bootable, color(colorReset))
				}

				for i := 0; i < bootable; i++ {
					sim := shutdownSims[i]
					logger.Info("Starting simulator %d/%d: %s (%s)", i+1, bootable, sim.Name, sim.UDID)
					fmt.Printf("  %s⏳ Starting simulator %d/%d: %s%s\n", color(colorCyan), i+1, bootable, sim.Name, color(colorReset))

					udid, err := simulatorMgr.Start(sim.UDID, timeout)
					if err != nil {
						logger.Error("Simulator %s failed, cleaning up", sim.Name)
						if shutdownErr := simulatorMgr.ShutdownAll(); shutdownErr != nil {
							logger.Error("Failed to cleanup simulators after partial start: %v", shutdownErr)
						}
						return false, nil, fmt.Errorf("failed to start simulator %s: %w", sim.Name, err)
					}

					deviceIDs = append(deviceIDs, udid)
					logger.Info("Simulator started: %s (%d/%d)", sim.Name, i+1, bootable)
					fmt.Printf("  %s✓ Simulator started: %s (%s)%s\n", color(colorGreen), sim.Name, udid, color(colorReset))
				}

				// Phase 2: Create new simulators if still not enough
				stillNeeded := cfg.Parallel - len(deviceIDs)
				if stillNeeded > 0 {
					logger.Info("Still need %d more simulator(s), creating new ones", stillNeeded)

					iosRuntime, err := simulator.LatestIOSRuntime()
					if err != nil {
						if shutdownErr := simulatorMgr.ShutdownAll(); shutdownErr != nil {
							logger.Error("Failed to cleanup simulators: %v", shutdownErr)
						}
						return false, nil, fmt.Errorf("cannot create simulators: %w", err)
					}

					fmt.Printf("  %s⏳ Creating %d new simulator(s) (iOS %s)...%s\n", color(colorCyan), stillNeeded, iosRuntime.Version, color(colorReset))

					for i := 0; i < stillNeeded; i++ {
						// Pick a device type (cycle through available iPhones)
						deviceType := iosRuntime.DeviceTypes[i%len(iosRuntime.DeviceTypes)]
						simName := fmt.Sprintf("choreo-%d", i+1)

						logger.Info("Creating simulator %d/%d: %s (%s)", i+1, stillNeeded, simName, deviceType)
						fmt.Printf("  %s⏳ Creating simulator %d/%d: %s%s\n", color(colorCyan), i+1, stillNeeded, simName, color(colorReset))

						udid, err := simulatorMgr.CreateAndStart(simName, deviceType, iosRuntime.Identifier, timeout)
						if err != nil {
							logger.Error("Failed to create simulator %d/%d, cleaning up", i+1, stillNeeded)
							if shutdownErr := simulatorMgr.ShutdownAll(); shutdownErr != nil {
								logger.Error("Failed to cleanup simulators: %v", shutdownErr)
							}
							return false, nil, fmt.Errorf("failed to create simulator: %w", err)
						}

						deviceIDs = append(deviceIDs, udid)
						logger.Info("Simulator created and started: %s (%d/%d)", udid, i+1, stillNeeded)
						fmt.Printf("  %s✓ Simulator created: %s (%s)%s\n", color(colorGreen), simName, udid, color(colorReset))
					}
				}
			} else if needed > 0 {
				// Need more devices but auto-start is disabled - build helpful error
				return false, nil, buildParallelDeviceError(cfg, len(deviceIDs))
			}
		}
		printSetupSuccess(fmt.Sprintf("Using %d device(s) for parallel execution", len(deviceIDs)))
		fmt.Println()
		fmt.Printf("  %sℹ Parallel Mode:%s\n", color(colorCyan), color(colorReset))
		fmt.Println("    During execution, only brief status updates will be shown to avoid")
		fmt.Println("    messy interleaved output. Detailed results will be displayed after")
		fmt.Println("    all tests complete.")
		fmt.Println()
	}

	printSetupSuccess(fmt.Sprintf("Report directory: %s", cfg.OutputDir))
	fmt.Printf("\n%sExecution%s\n", color(colorBold), color(colorReset))
	fmt.Println(strings.Repeat("─", 40))

	return needsParallel, deviceIDs, nil
}

// executeFlowsWithMode executes flows using the appropriate execution mode.

func checkDeviceAvailable(deviceID, platform string) error {
	if platform == "ios" {
		// Check iOS device/simulator availability via port
		port := wdadriver.PortFromUDID(deviceID)
		if isPortInUse(port) {
			return fmt.Errorf("device is in use (port %d already bound)", port)
		}
	} else {
		// Check Android device availability via socket
		// For emulators, deviceID is like "emulator-5554"
		// For physical devices, it's the serial number
		socketPath := fmt.Sprintf("/tmp/uia2-%s.sock", deviceID)
		if isSocketInUse(socketPath) {
			return fmt.Errorf("device is in use (socket %s already bound)", socketPath)
		}

		// Also verify device is connected via adb
		cmd := exec.Command("adb", "-s", deviceID, "get-state")
		output, err := cmd.Output()
		if err != nil {
			return fmt.Errorf("device not found or not connected")
		}
		if strings.TrimSpace(string(output)) != "device" {
			return fmt.Errorf("device state is not 'device': %s", strings.TrimSpace(string(output)))
		}
	}
	return nil
}

// enhanceNoDevicesError enhances error suggestions with actual command context.
// Emulator flags are global flags, so they must appear before the "test" subcommand.

func enhanceNoDevicesError(noDevErr *device.NoDevicesError, cfg *RunConfig) {
	// Split os.Args into: binary + global flags vs "test" subcommand + its args.
	// Example: choreo --platform android test flow.yaml
	//   → globalPart = "choreo --platform android"
	//   → testPart   = "test flow.yaml"
	args := os.Args
	globalPart := args[0] // at minimum the binary name
	testPart := ""
	for i := 1; i < len(args); i++ {
		if args[i] == "test" {
			globalPart = strings.Join(args[:i], " ")
			testPart = " " + strings.Join(args[i:], " ")
			break
		}
	}
	// If no "test" subcommand found, treat entire command as global
	if testPart == "" {
		globalPart = strings.Join(args, " ")
	}

	logger.Debug("Enhancing NoDevicesError: global=%q test=%q", globalPart, testPart)

	// Build suggestions inserting flags between global part and test part
	for i, suggestion := range noDevErr.Suggestions {
		if strings.Contains(suggestion, "--auto-start-emulator <flow>") {
			noDevErr.Suggestions[i] = strings.ReplaceAll(suggestion,
				"choreo --auto-start-emulator <flow>",
				globalPart+" --auto-start-emulator"+testPart)
		} else if strings.Contains(suggestion, "--start-emulator") && strings.Contains(suggestion, "<flow>") {
			parts := strings.Fields(suggestion)
			var avdName string
			for j, part := range parts {
				if part == "--start-emulator" && j+1 < len(parts) {
					avdName = parts[j+1]
					break
				}
			}
			noDevErr.Suggestions[i] = strings.ReplaceAll(suggestion,
				"choreo --start-emulator "+avdName+" <flow>",
				globalPart+" --start-emulator "+avdName+testPart)
		} else if strings.Contains(suggestion, "--parallel") && strings.Contains(suggestion, "<flows>") {
			parts := strings.Fields(suggestion)
			var parallelCount string
			for j, part := range parts {
				if part == "--parallel" && j+1 < len(parts) {
					parallelCount = parts[j+1]
					break
				}
			}
			noDevErr.Suggestions[i] = strings.ReplaceAll(suggestion,
				"choreo --parallel "+parallelCount+" --auto-start-emulator <flows>",
				globalPart+" --parallel "+parallelCount+" --auto-start-emulator"+testPart)
		}
	}

	logger.Debug("Enhanced suggestions count: %d", len(noDevErr.Suggestions))
	for i, s := range noDevErr.Suggestions {
		logger.Debug("  Suggestion %d: %s", i+1, s)
	}
}

// buildParallelDeviceError creates a helpful error when --parallel needs more devices.

func buildParallelDeviceError(cfg *RunConfig, found int) error {
	msg := fmt.Sprintf("--parallel %d requires %d devices but only found %d\n", cfg.Parallel, cfg.Parallel, found)

	// Try to list available AVDs
	avds, _ := emulator.ListAVDs()
	if len(avds) > 0 {
		msg += "\nAvailable AVDs:\n"
		for _, avd := range avds {
			msg += fmt.Sprintf("  - %s\n", avd.Name)
		}
	}

	msg += "\nOptions:\n"
	optNum := 1

	if found > 0 {
		msg += fmt.Sprintf("  %d. Connect %d more device(s) via USB\n", optNum, cfg.Parallel-found)
		optNum++
	} else {
		msg += fmt.Sprintf("  %d. Connect %d device(s) via USB (enable USB debugging)\n", optNum, cfg.Parallel)
		optNum++
	}

	if len(avds) > 0 {
		// Build the actual command the user would run
		args := os.Args
		globalPart := args[0]
		testPart := ""
		for i := 1; i < len(args); i++ {
			if args[i] == "test" {
				globalPart = strings.Join(args[:i], " ")
				testPart = " " + strings.Join(args[i:], " ")
				break
			}
		}
		if testPart == "" {
			globalPart = strings.Join(args, " ")
		}

		msg += fmt.Sprintf("  %d. Auto-start emulators: %s --auto-start-emulator%s\n", optNum, globalPart, testPart)
		optNum++

		msg += fmt.Sprintf("  %d. Start emulators manually:\n", optNum)
		limit := cfg.Parallel
		if limit > len(avds) {
			limit = len(avds)
		}
		for i := 0; i < limit; i++ {
			msg += fmt.Sprintf("     emulator -avd %s &\n", avds[i].Name)
		}
		if cfg.Parallel > len(avds) {
			msg += fmt.Sprintf("     (need %d more AVD(s) — create with: avdmanager create avd)\n", cfg.Parallel-len(avds))
		}
	} else {
		msg += fmt.Sprintf("  %d. Create AVDs: avdmanager create avd --name <name> --package <system-image>\n", optNum)
	}

	return fmt.Errorf("%s", msg)
}

// buildNotEnoughAVDsError creates a helpful error when --parallel N requires more
// unique AVDs than are available. Each parallel emulator needs its own AVD because
// Android locks the AVD directory at boot, preventing the same AVD from running twice.

func buildNotEnoughAVDsError(cfg *RunConfig, existingDevices int, avds []emulator.AVDInfo) error {
	needed := cfg.Parallel - existingDevices
	msg := fmt.Sprintf("--parallel %d needs %d emulator(s) but only %d AVD(s) available\n", cfg.Parallel, needed, len(avds))
	msg += "\nEach emulator requires a unique AVD (Android locks the AVD directory at boot).\n"

	msg += "\nAvailable AVDs:\n"
	for _, avd := range avds {
		msg += fmt.Sprintf("  - %s\n", avd.Name)
	}

	msg += "\nOptions:\n"
	optNum := 1

	// Option: connect physical devices
	shortfall := needed - len(avds)
	msg += fmt.Sprintf("  %d. Connect %d more device(s) via USB (enable USB debugging)\n", optNum, shortfall)
	optNum++

	// Option: create more AVDs
	msg += fmt.Sprintf("  %d. Create %d more AVD(s):\n", optNum, shortfall)
	for i := len(avds); i < needed; i++ {
		msg += fmt.Sprintf("     avdmanager create avd --name Device_%d --package \"system-images;android-34;google_apis;x86_64\"\n", i+1)
	}

	return fmt.Errorf("%s", msg)
}

// getFirstDevice returns the first device from config, or empty string if none.

var autoDetectDevicesFn = autoDetectDevices

// autoDetectDevices finds N available devices for the specified platform.
// Returns device IDs that can be used for parallel execution.

func autoDetectDevices(platform string, count int) ([]string, error) {
	if count <= 0 {
		return nil, fmt.Errorf("device count must be positive")
	}

	platform = strings.ToLower(platform)
	switch platform {
	case "android", "":
		return autoDetectAndroidDevices(count)
	case "ios":
		return autoDetectIOSDevices(count)
	default:
		return nil, fmt.Errorf("unsupported platform for auto-detection: %s", platform)
	}
}

// executeParallel runs tests in parallel across multiple devices.

func validateDevicesAvailable(deviceIDs []string, platform string) error {
	printSetupStep(fmt.Sprintf("Checking availability of %d device(s)...", len(deviceIDs)))

	var unavailableDevices []string
	for i, deviceID := range deviceIDs {
		if err := checkDeviceAvailable(deviceID, platform); err != nil {
			unavailableDevices = append(unavailableDevices,
				fmt.Sprintf("  Device %d/%d (%s): %v", i+1, len(deviceIDs), deviceID, err))
		}
	}

	if len(unavailableDevices) > 0 {
		return fmt.Errorf("%d device(s) not available:\n%s\n\nAll devices must be available to start parallel execution",
			len(unavailableDevices), strings.Join(unavailableDevices, "\n"))
	}

	printSetupSuccess(fmt.Sprintf("All %d device(s) available", len(deviceIDs)))
	return nil
}

// createDeviceWorkers creates a worker for each device.
