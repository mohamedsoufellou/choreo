package studio

import "github.com/mohamedsoufellou/choreo/pkg/core"

// DeviceSummary describes a connected or available device.
type DeviceSummary struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Platform string `json:"platform"` // ios, android
	State    string `json:"state"`    // booted, device, offline, etc.
	Type     string `json:"type"`     // emulator, simulator, device
}

// FlowSummary describes a discoverable flow file.
type FlowSummary struct {
	Path    string `json:"path"`
	RelPath string `json:"relPath"`
	Name    string `json:"name"`
	Valid   bool   `json:"valid"`
	Error   string `json:"error,omitempty"`
}

// FlowsResponse is returned by GET /api/flows.
type FlowsResponse struct {
	Flows   []FlowSummary `json:"flows"`
	Folders []string      `json:"folders"`
}

// ReportSummary describes a generated HTML report.
type ReportSummary struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	Modified  int64  `json:"modified"`
	ReportURL string `json:"reportUrl"`
}

// AttachRequest is the body for POST /api/attach.
type AttachRequest struct {
	DeviceID string `json:"deviceId"`
	Platform string `json:"platform"`
	Driver   string `json:"driver"`
}

// AttachResponse is returned after a successful attach.
type AttachResponse struct {
	PlatformInfo *core.PlatformInfo `json:"platformInfo"`
}

// RunRequest is the body for POST /api/run.
type RunRequest struct {
	Flow           string `json:"flow"`
	StartStepIndex int    `json:"startStepIndex,omitempty"`
}

// RunResponse is returned when a flow run starts.
type RunResponse struct {
	RunID string `json:"runId"`
}

// Event is pushed to /ws/events subscribers.
type Event struct {
	Type           string `json:"type"` // attach, detach, flow, step, log, report, error, run_end
	Message        string `json:"message,omitempty"`
	Flow           string `json:"flow,omitempty"`
	FlowFile       string `json:"flowFile,omitempty"`
	StepIndex      int    `json:"stepIndex,omitempty"`
	StepDesc       string `json:"stepDesc,omitempty"`
	Passed         bool   `json:"passed,omitempty"`
	DurationMs     int64  `json:"durationMs,omitempty"`
	Error          string `json:"error,omitempty"`
	ReportPath     string `json:"reportPath,omitempty"`
	ReportURL      string `json:"reportUrl,omitempty"`
	Depth          int    `json:"depth,omitempty"`
	RunID          string `json:"runId,omitempty"`
	TotalFlows     int    `json:"totalFlows,omitempty"`
	FlowIndex      int    `json:"flowIndex,omitempty"`
	StartStepIndex int    `json:"startStepIndex,omitempty"`
	TotalSteps     int    `json:"totalSteps,omitempty"`
}
