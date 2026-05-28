// Package device provides Android device management via ADB.
package device

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// AndroidDevice manages an Android device connection via ADB.
type AndroidDevice struct {
	serial     string
	adbPath    string
	socketPath string // Unix socket path for UIAutomator2 (Linux/Mac)
	localPort  int    // TCP port for UIAutomator2 (Windows)

	driverSocketPath string // Unix socket path for DeviceLab Android Driver (Linux/Mac)
	driverLocalPort  int    // TCP port for DeviceLab Android Driver (Windows)
}

// DeviceInfo contains basic device information.
type DeviceInfo struct {
	Serial     string
	Model      string
	SDK        string
	Brand      string
	IsEmulator bool
}

// New creates an AndroidDevice for the given serial.
// If serial is empty, it auto-detects the connected device.
func New(serial string) (*AndroidDevice, error) {
	adbPath, err := findADB()
	if err != nil {
		return nil, err
	}

	// Auto-detect serial if not provided
	if serial == "" {
		serial, err = detectDeviceSerial(adbPath)
		if err != nil {
			return nil, fmt.Errorf("no device specified and auto-detect failed: %w", err)
		}
	}

	d := &AndroidDevice{
		serial:  serial,
		adbPath: adbPath,
	}

	// Verify device is connected
	if err := d.waitForDevice(5 * time.Second); err != nil {
		return nil, fmt.Errorf("device not found: %w", err)
	}

	return d, nil
}

// NoDevicesError is returned when no devices are connected, with helpful suggestions.
type NoDevicesError struct {
	Message       string
	AvailableAVDs []string
	Suggestions   []string
}

func (e *NoDevicesError) Error() string {
	msg := e.Message + "\n\n"

	if len(e.AvailableAVDs) > 0 {
		msg += "Available AVDs:\n"
		for _, avd := range e.AvailableAVDs {
			msg += fmt.Sprintf("  - %s\n", avd)
		}
		msg += "\n"
	}

	if len(e.Suggestions) > 0 {
		msg += "Options:\n"
		for i, s := range e.Suggestions {
			msg += fmt.Sprintf("  %d. %s\n", i+1, s)
		}
	}

	return msg
}

// detectDeviceSerial finds the first connected device serial.
// If no devices found, returns NoDevicesError with helpful suggestions.
func detectDeviceSerial(adbPath string) (string, error) {
	cmd := execCommand(adbPath, "devices")
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("adb devices failed: %w\nHint: Is adb server running? Try: adb start-server", err)
	}

	lines := strings.Split(string(out), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "List of") {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) >= 2 && parts[1] == "device" {
			return parts[0], nil
		}
	}

	// No devices found - provide helpful error with AVD suggestions
	return "", buildNoDevicesError()
}

// buildNoDevicesError creates a helpful error message with available AVDs and suggestions.
func buildNoDevicesError() error {
	noDevErr := &NoDevicesError{
		Message: "No Android devices or emulators found",
	}

	// Try to list available AVDs (import emulator package to avoid circular dependency)
	// We'll use exec directly here to keep dependencies simple
	avds := listAvailableAVDs()
	noDevErr.AvailableAVDs = avds

	// Build suggestions based on available AVDs
	noDevErr.Suggestions = []string{
		"Connect a physical device via USB (enable USB debugging)",
	}

	if len(avds) > 0 {
		noDevErr.Suggestions = append(
			noDevErr.Suggestions,
			fmt.Sprintf("Start emulator manually: emulator -avd %s", avds[0]),
			"Auto-start first AVD: choreo --auto-start-emulator <flow>",
			fmt.Sprintf("Start specific AVD: choreo --start-emulator %s <flow>", avds[0]),
		)

		// If multiple AVDs, suggest parallel execution
		if len(avds) >= 2 {
			noDevErr.Suggestions = append(
				noDevErr.Suggestions,
				fmt.Sprintf("Run in parallel on %d emulators: choreo --parallel %d --auto-start-emulator <flows>", len(avds), len(avds)),
			)
		}
	} else {
		noDevErr.Suggestions = append(
			noDevErr.Suggestions,
			"Create an AVD: avdmanager create avd --name <name> --package <system-image>",
			"Or create via Android Studio: Tools → Device Manager → Create Device",
		)
	}

	return noDevErr
}

// listAvailableAVDs returns list of AVD names using emulator binary.
// Returns empty slice if emulator not found or command fails.
func listAvailableAVDs() []string {
	// Try to find emulator binary
	emulatorPath := findEmulatorBinary()
	if emulatorPath == "" {
		return nil
	}

	// Run emulator -list-avds
	cmd := execCommand(emulatorPath, "-list-avds")
	out, err := cmd.Output()
	if err != nil {
		return nil
	}

	// Parse output (one AVD per line)
	var avds []string
	lines := strings.Split(string(out), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" {
			avds = append(avds, line)
		}
	}

	return avds
}

// findEmulatorBinary locates the emulator binary, returns empty string if not found.
func findEmulatorBinary() string {
	// Try ANDROID_HOME/emulator/emulator
	androidHome := os.Getenv("ANDROID_HOME")
	if androidHome == "" {
		androidHome = os.Getenv("ANDROID_SDK_ROOT")
	}
	if androidHome == "" {
		androidHome = os.Getenv("ANDROID_SDK_HOME")
	}

	if androidHome != "" {
		emulatorPath := filepath.Join(androidHome, "emulator", "emulator")
		if _, err := os.Stat(emulatorPath); err == nil {
			return emulatorPath
		}
	}

	// Try PATH
	if path, err := execLookPath("emulator"); err == nil {
		return path
	}

	return ""
}

// Serial returns the device serial number.
func (d *AndroidDevice) Serial() string {
	return d.serial
}

// Shell executes a shell command on the device.
func (d *AndroidDevice) Shell(cmd string) (string, error) {
	return d.adb("shell", cmd)
}

// Install installs an APK on the device.
func (d *AndroidDevice) Install(apkPath string) error {
	_, err := d.adb("install", "-r", "-g", apkPath)
	return err
}

// Uninstall removes a package from the device.
func (d *AndroidDevice) Uninstall(pkg string) error {
	_, err := d.adb("uninstall", pkg)
	return err
}

// GetAppVersion returns the version name of an installed app.
// Returns empty string if app is not installed or version cannot be determined.
func (d *AndroidDevice) GetAppVersion(packageName string) string {
	if packageName == "" {
		return ""
	}

	out, err := d.Shell(fmt.Sprintf("dumpsys package %s | grep versionName", packageName))
	if err != nil {
		return ""
	}

	// Parse output: "    versionName=2.2.0"
	lines := strings.Split(out, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "versionName=") {
			version := strings.TrimPrefix(line, "versionName=")
			return strings.TrimSpace(version)
		}
	}

	return ""
}

// IsInstalled checks if a package is installed.
func (d *AndroidDevice) IsInstalled(pkg string) bool {
	out, err := d.Shell("pm list packages " + pkg)
	if err != nil {
		return false
	}
	return strings.Contains(out, "package:"+pkg)
}

// Forward creates a port forward from local to device.
func (d *AndroidDevice) Forward(localPort, remotePort int) error {
	_, err := d.adb("forward", fmt.Sprintf("tcp:%d", localPort), fmt.Sprintf("tcp:%d", remotePort))
	return err
}

// RemoveForward removes a port forward.
func (d *AndroidDevice) RemoveForward(localPort int) error {
	_, err := d.adb("forward", "--remove", fmt.Sprintf("tcp:%d", localPort))
	return err
}

// RemoveAllForwards removes all port forwards for this device.
func (d *AndroidDevice) RemoveAllForwards() error {
	_, err := d.adb("forward", "--remove-all")
	return err
}

// ForwardSocket forwards a Unix socket to a device TCP port.
func (d *AndroidDevice) ForwardSocket(socketPath string, remotePort int) error {
	_, err := d.adb("forward", fmt.Sprintf("localfilesystem:%s", socketPath), fmt.Sprintf("tcp:%d", remotePort))
	return err
}

// RemoveSocketForward removes a Unix socket forward.
func (d *AndroidDevice) RemoveSocketForward(socketPath string) error {
	_, err := d.adb("forward", "--remove", fmt.Sprintf("localfilesystem:%s", socketPath))
	return err
}

// ForwardToAbstractSocket forwards a local Unix socket to a device abstract socket.
// Used for CDP WebView connections: localfilesystem:/tmp/cdp-<serial>.sock → localabstract:<socket>
func (d *AndroidDevice) ForwardToAbstractSocket(localSocketPath, remoteSocketName string) error {
	_, err := d.adb("forward", fmt.Sprintf("localfilesystem:%s", localSocketPath), fmt.Sprintf("localabstract:%s", remoteSocketName))
	return err
}

// ForwardTCPToAbstractSocket forwards a local TCP port to a device abstract socket.
// Used for browser CDP connections: tcp:<port> → localabstract:<socket>
func (d *AndroidDevice) ForwardTCPToAbstractSocket(localPort int, remoteSocketName string) error {
	_, err := d.adb("forward", fmt.Sprintf("tcp:%d", localPort), fmt.Sprintf("localabstract:%s", remoteSocketName))
	return err
}

// RemoveTCPForward removes a TCP port forward.
func (d *AndroidDevice) RemoveTCPForward(localPort int) error {
	_, err := d.adb("forward", "--remove", fmt.Sprintf("tcp:%d", localPort))
	return err
}

// CDPSocketPath returns the local Unix socket path for CDP WebView forwarding.
func (d *AndroidDevice) CDPSocketPath() string {
	return fmt.Sprintf("/tmp/cdp-%s.sock", d.serial)
}

// DefaultSocketPath returns the default Unix socket path for this device.
func (d *AndroidDevice) DefaultSocketPath() string {
	return fmt.Sprintf("/tmp/uia2-%s.sock", d.serial)
}

// SocketPath returns the current UIAutomator2 socket path (empty if not started or on Windows).
func (d *AndroidDevice) SocketPath() string {
	return d.socketPath
}

// LocalPort returns the current UIAutomator2 TCP port (0 if not started or on Linux/Mac).
func (d *AndroidDevice) LocalPort() int {
	return d.localPort
}

// Info returns device information.
func (d *AndroidDevice) Info() (DeviceInfo, error) {
	info := DeviceInfo{Serial: d.serial}

	if model, err := d.Shell("getprop ro.product.model"); err == nil {
		info.Model = strings.TrimSpace(model)
	}
	if sdk, err := d.Shell("getprop ro.build.version.sdk"); err == nil {
		info.SDK = strings.TrimSpace(sdk)
	}
	if brand, err := d.Shell("getprop ro.product.brand"); err == nil {
		info.Brand = strings.TrimSpace(brand)
	}

	// Check if emulator
	chars, _ := d.Shell("getprop ro.kernel.qemu")
	info.IsEmulator = strings.TrimSpace(chars) == "1"

	return info, nil
}

// adb executes an ADB command.
func (d *AndroidDevice) adb(args ...string) (string, error) {
	cmdArgs := make([]string, 0, len(args)+2)
	if d.serial != "" {
		cmdArgs = append(cmdArgs, "-s", d.serial)
	}
	cmdArgs = append(cmdArgs, args...)

	cmd := execCommand(d.adbPath, cmdArgs...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		errMsg := stderr.String()
		if errMsg == "" {
			errMsg = stdout.String()
		}
		return "", fmt.Errorf("adb %s: %w: %s", strings.Join(args, " "), err, errMsg)
	}

	return stdout.String(), nil
}

// waitForDevice waits for the device to be available.
func (d *AndroidDevice) waitForDevice(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if d.isConnected() {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("timeout waiting for device %s", d.serial)
}

// isConnected checks if the device is connected.
func (d *AndroidDevice) isConnected() bool {
	out, err := d.adb("get-state")
	if err != nil {
		return false
	}
	return strings.TrimSpace(out) == "device"
}

// ListUserPackages returns the list of user-installed (third-party) package names on the device.
// Uses `pm list packages -3` which lists only non-system packages.
func (d *AndroidDevice) ListUserPackages() ([]string, error) {
	out, err := d.Shell("pm list packages -3")
	if err != nil {
		return nil, fmt.Errorf("pm list packages -3: %w", err)
	}
	var pkgs []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "package:") {
			pkg := strings.TrimPrefix(line, "package:")
			if pkg != "" {
				pkgs = append(pkgs, pkg)
			}
		}
	}
	return pkgs, nil
}

// GetForegroundPackage returns the package name of the app currently in the foreground.
// Tries multiple dumpsys strategies that work across Android versions.
func (d *AndroidDevice) GetForegroundPackage() (string, error) {
	// Strategy 1: dumpsys window (works on most versions)
	out, err := d.Shell("dumpsys window | grep -E 'mCurrentFocus|mFocusedApp'")
	if err == nil {
		for _, line := range strings.Split(out, "\n") {
			line = strings.TrimSpace(line)
			// Format: Window{... u0 com.example.app/com.example.app.MainActivity}
			// or: mCurrentFocus=Window{... com.example.app/...}
			if idx := strings.Index(line, "{"); idx != -1 {
				brace := line[idx+1:]
				parts := strings.Fields(brace)
				for _, p := range parts {
					if strings.Contains(p, "/") {
						pkg := strings.SplitN(p, "/", 2)[0]
						if strings.Contains(pkg, ".") {
							return pkg, nil
						}
					}
				}
			}
		}
	}

	// Strategy 2: dumpsys activity (works on newer Android)
	out, err = d.Shell("dumpsys activity | grep mResumedActivity")
	if err == nil {
		for _, line := range strings.Split(out, "\n") {
			line = strings.TrimSpace(line)
			// Format: mResumedActivity: ActivityRecord{... u0 com.example.app/.MainActivity t42}
			if idx := strings.Index(line, "u0 "); idx != -1 {
				rest := strings.TrimSpace(line[idx+3:])
				if slash := strings.Index(rest, "/"); slash != -1 {
					pkg := rest[:slash]
					if strings.Contains(pkg, ".") {
						return pkg, nil
					}
				}
			}
		}
	}

	return "", fmt.Errorf("could not determine foreground package")
}

// ExtractPackageName extracts the Android package name from a local APK file.
// Tries aapt and aapt2 from PATH and ANDROID_HOME/build-tools.
// Returns an error if neither tool is available or the APK is unreadable.
func ExtractPackageName(apkPath string) (string, error) {
	for _, toolPath := range findBuildToolPaths() {
		if pkg, err := runAaptExtract(toolPath, apkPath); err == nil && pkg != "" {
			return pkg, nil
		}
	}
	return "", fmt.Errorf(
		"cannot extract package name from APK: aapt/aapt2 not found in PATH or ANDROID_HOME/build-tools; " +
			"install Android SDK build-tools or specify --app-id manually",
	)
}

// findBuildToolPaths returns candidate paths for aapt and aapt2 tools,
// checking PATH first, then ANDROID_HOME/build-tools (latest version first).
func findBuildToolPaths() []string {
	var paths []string

	// PATH first
	for _, tool := range []string{"aapt", "aapt2"} {
		if p, err := execLookPath(tool); err == nil {
			paths = append(paths, p)
		}
	}

	// ANDROID_HOME/build-tools/<version>/{aapt,aapt2}
	androidHome := ""
	for _, env := range []string{"ANDROID_HOME", "ANDROID_SDK_ROOT", "ANDROID_SDK_HOME"} {
		if v := os.Getenv(env); v != "" {
			androidHome = v
			break
		}
	}
	if androidHome != "" {
		buildToolsDir := filepath.Join(androidHome, "build-tools")
		entries, err := os.ReadDir(buildToolsDir)
		if err == nil {
			// Iterate latest version first (ReadDir returns alphabetical; reverse for descending version)
			for i := len(entries) - 1; i >= 0; i-- {
				e := entries[i]
				if !e.IsDir() {
					continue
				}
				for _, tool := range []string{"aapt2", "aapt"} { // prefer aapt2
					p := filepath.Join(buildToolsDir, e.Name(), tool)
					if _, err := os.Stat(p); err == nil {
						paths = append(paths, p)
					}
				}
			}
		}
	}

	return paths
}

// runAaptExtract runs aapt or aapt2 to extract the package name from an APK.
func runAaptExtract(toolPath, apkPath string) (string, error) {
	toolName := strings.ToLower(filepath.Base(toolPath))

	var cmd interface{ Output() ([]byte, error) }
	if strings.HasSuffix(toolName, "aapt2") {
		// aapt2 dump packagename <apk> → outputs package name directly
		cmd = execCommand(toolPath, "dump", "packagename", apkPath)
	} else {
		// aapt dump badging <apk> → first line: package: name='com.example'
		cmd = execCommand(toolPath, "dump", "badging", apkPath)
	}

	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	output := strings.TrimSpace(string(out))

	if strings.HasSuffix(toolName, "aapt2") {
		// aapt2: output is just the package name (possibly with trailing newline)
		pkg := strings.SplitN(output, "\n", 2)[0]
		return strings.TrimSpace(pkg), nil
	}

	// aapt: look for "package: name='com.example.app'"
	for _, line := range strings.Split(output, "\n") {
		if !strings.HasPrefix(line, "package:") {
			continue
		}
		if idx := strings.Index(line, "name='"); idx != -1 {
			rest := line[idx+6:]
			if end := strings.Index(rest, "'"); end != -1 {
				return rest[:end], nil
			}
		}
	}
	return "", fmt.Errorf("package name not found in aapt output")
}

// findADB locates the ADB binary.
func findADB() (string, error) {
	// Try PATH first
	if path, err := execLookPath("adb"); err == nil {
		return path, nil
	}

	// Try ANDROID_HOME/platform-tools/adb
	for _, env := range []string{"ANDROID_HOME", "ANDROID_SDK_ROOT", "ANDROID_SDK_HOME"} {
		if androidHome := os.Getenv(env); androidHome != "" {
			p := filepath.Join(androidHome, "platform-tools", "adb")
			if _, err := os.Stat(p); err == nil {
				return p, nil
			}
		}
	}

	return "", fmt.Errorf("adb not found in PATH or ANDROID_HOME/platform-tools; ensure Android SDK is installed")
}
