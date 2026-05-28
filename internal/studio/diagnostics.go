package studio

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/mohamedsoufellou/choreo/pkg/device"
	"github.com/mohamedsoufellou/choreo/pkg/emulator"
	"github.com/mohamedsoufellou/choreo/pkg/simulator"
)

// DiagnosticsResponse is what /api/diagnostics returns to the launcher UI.
type DiagnosticsResponse struct {
	Checks      []DiagnosticCheck `json:"checks"`
	Devices     []DeviceSummary   `json:"devices"`
	AVDs        []DiagnosticAVD   `json:"avds"`
	Simulators  []DiagnosticSim   `json:"simulators"`
	GeneratedAt time.Time         `json:"generatedAt"`
	Platform    string            `json:"platform"`
}

// DiagnosticCheck is a single environment probe rendered as a card.
//
// Status is one of:
//   - "ok"    : check passed; the system is good to go.
//   - "warn"  : non-fatal — Studio still works but a feature may be degraded.
//   - "error" : Studio cannot launch reliably without remediating this.
//   - "info"  : informational only (e.g. API key set / unset).
type DiagnosticCheck struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Status   string `json:"status"`
	Detail   string `json:"detail,omitempty"`
	Hint     string `json:"hint,omitempty"`
	Required bool   `json:"required"`
}

// DiagnosticAVD is a thin wire-format wrapper for an emulator AVD entry.
type DiagnosticAVD struct {
	Name    string `json:"name"`
	Running bool   `json:"running"`
}

// DiagnosticSim is a thin wire-format wrapper for an iOS simulator entry.
type DiagnosticSim struct {
	UDID    string `json:"udid"`
	Name    string `json:"name"`
	Runtime string `json:"runtime"`
	State   string `json:"state"`
}

func (s *Server) handleDiagnostics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	resp := s.collectDiagnostics()
	writeJSON(w, http.StatusOK, resp)
}

// collectDiagnostics runs all detection probes. Each probe is independent and
// failure-isolated so one missing tool doesn't poison the whole report.
func (s *Server) collectDiagnostics() DiagnosticsResponse {
	out := DiagnosticsResponse{
		GeneratedAt: time.Now().UTC(),
		Platform:    runtime.GOOS,
		Checks:      []DiagnosticCheck{},
		Devices:     []DeviceSummary{},
		AVDs:        []DiagnosticAVD{},
		Simulators:  []DiagnosticSim{},
	}

	out.Checks = append(out.Checks, checkADB())
	out.Checks = append(out.Checks, checkAndroidHome())
	if runtime.GOOS == "darwin" {
		out.Checks = append(out.Checks, checkXcodeCLI())
	}
	out.Checks = append(out.Checks, checkChrome())
	out.Checks = append(out.Checks, checkPort(9080))
	out.Checks = append(out.Checks, checkAPIKey("ANTHROPIC_API_KEY", "Anthropic API key"))
	out.Checks = append(out.Checks, checkAPIKey("OPENAI_API_KEY", "OpenAI API key"))
	out.Checks = append(out.Checks, s.checkWDABundleID())

	if devs, err := listDevices(); err == nil {
		out.Devices = devs
	}
	out.AVDs = listAVDsForDiagnostics()
	if runtime.GOOS == "darwin" {
		out.Simulators = listSimulatorsForDiagnostics()
	}

	return out
}

// --- individual checks -------------------------------------------------------

func checkADB() DiagnosticCheck {
	c := DiagnosticCheck{
		ID:       "adb",
		Label:    "Android Debug Bridge (adb)",
		Required: false, // only required if user wants Android — we surface it but don't block
		Hint:     "Install the Android SDK Platform Tools or run: brew install --cask android-platform-tools",
	}
	path, err := exec.LookPath("adb")
	if err != nil {
		c.Status = "warn"
		c.Detail = "adb not found in PATH"
		return c
	}
	out, err := exec.Command(path, "version").Output()
	if err != nil {
		c.Status = "warn"
		c.Detail = "adb found but `adb version` failed: " + err.Error()
		return c
	}
	c.Status = "ok"
	c.Detail = firstLine(string(out))
	return c
}

func checkAndroidHome() DiagnosticCheck {
	c := DiagnosticCheck{
		ID:    "android-home",
		Label: "ANDROID_HOME / Android SDK",
		Hint:  "Set ANDROID_HOME to your Android SDK root (usually ~/Library/Android/sdk on macOS).",
	}
	for _, key := range []string{"ANDROID_HOME", "ANDROID_SDK_ROOT", "ANDROID_SDK_HOME"} {
		if v := os.Getenv(key); v != "" {
			if _, err := os.Stat(v); err == nil {
				c.Status = "ok"
				c.Detail = key + "=" + v
				return c
			}
		}
	}
	c.Status = "warn"
	c.Detail = "no Android SDK env var set"
	return c
}

func checkXcodeCLI() DiagnosticCheck {
	c := DiagnosticCheck{
		ID:    "xcode-cli",
		Label: "Xcode Command Line Tools",
		Hint:  "Install with: xcode-select --install",
	}
	if _, err := exec.LookPath("xcrun"); err != nil {
		c.Status = "warn"
		c.Detail = "xcrun not on PATH"
		return c
	}
	out, err := exec.Command("xcode-select", "-p").Output()
	if err != nil {
		c.Status = "warn"
		c.Detail = "xcode-select -p failed"
		return c
	}
	c.Status = "ok"
	c.Detail = strings.TrimSpace(string(out))
	return c
}

func checkChrome() DiagnosticCheck {
	c := DiagnosticCheck{
		ID:    "chrome",
		Label: "Chrome / Chromium",
		Hint:  "Install Google Chrome to enable web flow testing.",
	}
	candidates := []string{
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
		"google-chrome",
		"chromium",
		"chrome",
	}
	for _, cand := range candidates {
		if strings.HasPrefix(cand, "/") {
			if _, err := os.Stat(cand); err == nil {
				c.Status = "ok"
				c.Detail = cand
				return c
			}
			continue
		}
		if path, err := exec.LookPath(cand); err == nil {
			c.Status = "ok"
			c.Detail = path
			return c
		}
	}
	c.Status = "info"
	c.Detail = "no Chrome found"
	return c
}

func checkPort(port int) DiagnosticCheck {
	c := DiagnosticCheck{
		ID:    fmt.Sprintf("port-%d", port),
		Label: fmt.Sprintf("Studio port %d", port),
		Hint:  fmt.Sprintf("Another process is using port %d. Stop it or pass --addr :PORT.", port),
	}
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		// If WE are already listening (which is the normal case once the GUI
		// boots), report this as ok rather than scaring the user.
		c.Status = "ok"
		c.Detail = "in use (likely by this Studio instance)"
		return c
	}
	_ = ln.Close()
	c.Status = "ok"
	c.Detail = "available"
	return c
}

func checkAPIKey(envVar, label string) DiagnosticCheck {
	c := DiagnosticCheck{
		ID:    "key-" + strings.ToLower(envVar),
		Label: label,
		Hint:  "Set " + envVar + " in your shell to enable AI features.",
	}
	if v := strings.TrimSpace(os.Getenv(envVar)); v != "" {
		c.Status = "ok"
		c.Detail = "set (" + maskKey(v) + ")"
		return c
	}
	c.Status = "info"
	c.Detail = "not set"
	return c
}

func (s *Server) checkWDABundleID() DiagnosticCheck {
	c := DiagnosticCheck{
		ID:    "wda-bundle",
		Label: "WDA bundle ID",
		Hint:  "Pass --wda-bundle-id when running iOS flows on real devices.",
	}
	if s.opts.Config != nil && strings.TrimSpace(s.opts.Config.WDABundleID) != "" {
		c.Status = "ok"
		c.Detail = s.opts.Config.WDABundleID
		return c
	}
	c.Status = "info"
	c.Detail = "default"
	return c
}

// --- listings ----------------------------------------------------------------

func listAVDsForDiagnostics() []DiagnosticAVD {
	out := []DiagnosticAVD{}
	avds, err := emulator.ListAVDs()
	if err != nil {
		return out
	}
	running := emulator.RunningAVDNames()
	for _, a := range avds {
		out = append(out, DiagnosticAVD{Name: a.Name, Running: running[a.Name]})
	}
	return out
}

func listSimulatorsForDiagnostics() []DiagnosticSim {
	out := []DiagnosticSim{}
	sims, err := simulator.ListIOSSimulators()
	if err != nil {
		return out
	}
	for _, sim := range sims {
		out = append(out, DiagnosticSim{
			UDID:    sim.UDID,
			Name:    sim.Name,
			Runtime: sim.Runtime,
			State:   sim.State,
		})
	}
	return out
}

// --- helpers -----------------------------------------------------------------

// referenced to keep the pkg/device import meaningful for future
// real-device-only checks. Currently device data flows through listDevices().
var _ = device.ErrNoDevices

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return strings.TrimSpace(s)
}

func maskKey(s string) string {
	if len(s) <= 8 {
		return "***"
	}
	return s[:4] + "…" + s[len(s)-4:]
}
