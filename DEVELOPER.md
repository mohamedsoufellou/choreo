# Developer Guide

How the code is organized and how to extend it.

## Architecture

```
┌─────────────┐     ┌─────────────┐     ┌─────────────┐
│    YAML     │────▶│   Executor  │────▶│   Report    │
│   Parser    │     │   (Driver)  │     │  Generator  │
└─────────────┘     └─────────────┘     └─────────────┘
     pkg/flow         pkg/executor         pkg/report
                           │
                    pkg/core + pkg/driver/*
```

Entry point: `cmd/choreo/main.go` → `internal/cli`.

See [docs/architecture.md](docs/architecture.md) for the full layer diagram and
`pkg/` vs `internal/` boundaries.

## Packages

| Package | Purpose |
|---------|---------|
| `internal/cli` | CLI commands and argument parsing |
| `pkg/config` | Configuration and `CHOREO_HOME` resolution |
| `pkg/core` | Core types: Driver interface, CommandResult, Status, Artifacts |
| `pkg/device` | Android device management via ADB |
| `pkg/driver/appium` | Appium driver (Android/iOS, local and cloud) |
| `pkg/driver/uiautomator2` | UIAutomator2 driver (Android, direct) |
| `pkg/driver/wda` | WebDriverAgent driver (iOS) |
| `pkg/driver/mock` | Mock driver for testing |
| `pkg/executor` | Flow runner — orchestrates step execution and callbacks |
| `pkg/flow` | YAML parsing, Step types, Selectors |
| `pkg/jsengine` | JavaScript evaluation engine (evalScript, assertTrue) |
| `pkg/report` | JSON and HTML report generation |
| `pkg/uia2client` | UIAutomator2 HTTP protocol client |
| `pkg/validator` | Pre-execution flow validation and tag filtering |
| `internal/studio` | Studio HTTP server, agent loop, embedded UI |

## Key Interfaces

### Driver (`pkg/core/driver.go`)

The abstraction all backends implement:

```go
type Driver interface {
    Execute(step flow.Step) *CommandResult
    Screenshot() ([]byte, error)
    Hierarchy() ([]byte, error)
    GetState() *StateSnapshot
    GetPlatformInfo() *PlatformInfo
    SetFindTimeout(ms int)
    SetWaitForIdleTimeout(ms int) error
}
```

### Step (`pkg/flow/step.go`)

All flow steps implement:

```go
type Step interface {
    Type() StepType
    IsOptional() bool
    Label() string
    Describe() string
}
```

## How to Add a New Driver

### 1. Create the driver package

```
pkg/driver/mydriver/
├── driver.go       # Driver implementation
├── driver_test.go  # Tests
└── commands.go     # Command implementations
```

### 2. Implement the Driver interface

```go
package mydriver

import (
    "github.com/mohamedsoufellou/choreo/pkg/core"
    "github.com/mohamedsoufellou/choreo/pkg/flow"
)

type Driver struct {
    findTimeout int
}

func (d *Driver) Execute(step flow.Step) *core.CommandResult {
    switch s := step.(type) {
    case *flow.TapOnStep:
        return d.executeTap(s)
    case *flow.InputTextStep:
        return d.executeInputText(s)
    default:
        return &core.CommandResult{
            Success: false,
            Error:   fmt.Errorf("unsupported step: %s", step.Type()),
        }
    }
}

func (d *Driver) Screenshot() ([]byte, error)       { /* capture screenshot */ }
func (d *Driver) Hierarchy() ([]byte, error)         { /* capture UI hierarchy */ }
func (d *Driver) GetState() *core.StateSnapshot      { /* return current state */ }
func (d *Driver) GetPlatformInfo() *core.PlatformInfo { /* return platform info */ }
func (d *Driver) SetFindTimeout(ms int)              { d.findTimeout = ms }
func (d *Driver) SetWaitForIdleTimeout(ms int) error  { return nil }
```

### 3. Register the driver

Wire it up in `internal/cli/test.go` where drivers are selected based on the `--driver` flag.

## How to Add a New Step Type

### 1. Add the step type constant in `pkg/flow/step.go`

```go
const (
    StepMyNewCommand StepType = "myNewCommand"
)
```

### 2. Create the step struct

```go
type MyNewCommandStep struct {
    BaseStep `yaml:",inline"`
    Target   string `yaml:"target"`
}

func (s *MyNewCommandStep) Describe() string {
    return fmt.Sprintf("myNewCommand on %s", s.Target)
}
```

### 3. Add parsing in `pkg/flow/parser.go`

Add a case to `parseStep()` for the new command key.

### 4. Add driver handling

In each driver's `Execute()` method, add a `case *flow.MyNewCommandStep` branch.

### 5. Add tests

- Parser test in `pkg/flow/parser_test.go`
- Driver test in `pkg/driver/<driver>/driver_test.go`

## Result Model

```
SuiteResult
├── Flows []FlowResult
│   ├── PlatformInfo
│   ├── OnFlowStart []StepResult
│   ├── Steps []StepResult
│   │   ├── Status (passed/failed/skipped/warned/errored)
│   │   ├── Duration
│   │   ├── Error
│   │   ├── Attachments (screenshots, hierarchy)
│   │   └── SubFlowResult (for runFlow steps)
│   └── OnFlowComplete []StepResult
└── Summary (passed/failed/skipped counts)
```

## Status Values

| Status | Meaning |
|--------|---------|
| `pending` | Not yet executed |
| `running` | Currently executing |
| `passed` | Completed successfully |
| `failed` | Assertion/expectation failed |
| `errored` | Unexpected error occurred |
| `skipped` | Skipped (condition not met) |
| `warned` | Passed with warnings |

## MCP Server (LLM Emulator Control)

Choreo ships a **standalone stdio MCP server** so Cursor, Claude Desktop, or any MCP client can list, attach, see, and control local emulators without opening Studio UI.

### Start the server

```bash
choreo mcp
choreo mcp --device emulator-5554 --platform android --driver uiautomator2
```

Logs go to **stderr**; stdout is reserved for the MCP wire protocol.

### Cursor configuration

Add to `.cursor/mcp.json` (use an absolute path if `choreo` is not on `PATH`):

```json
{
  "mcpServers": {
    "choreo": {
      "command": "choreo",
      "args": ["mcp", "--platform", "android"],
      "env": {}
    }
  }
}
```

### Tools

| Tool | Purpose |
|------|---------|
| `list_devices` | Booted Android devices/emulators and iOS simulators |
| `launch_emulator` | Boot an Android AVD by name |
| `attach_device` / `detach_device` | Connect or release a driver session |
| `device_status` | Platform info, foreground app, orientation |
| `screenshot` | JPEG image + JSON summary (vision models) |
| `get_ui_tree` / `get_hierarchy_raw` | Parsed or raw UI hierarchy |
| `perform_step` | Any single Maestro step (no exploration allowlist) |
| `tap` / `device_action` | Coordinate tap or shorthand actions |
| `run_flow` / `stop_flow` | Execute or cancel a flow YAML file |
| `list_flows` / `read_flow` | Workspace flow helpers |

**Security:** MCP grants the connected LLM full local device control (tap, type, install, clear app data, run flows). Bindings are local stdio only; there is no auth layer.

Implementation: `internal/mcp/` (server), `internal/devicectl/` (shared device helpers), `internal/cli/mcp.go` (CLI entry).

## Choreo Studio

Studio is a local web UI started with `./choreo studio`. It serves an embedded React app from `internal/studio/assets/dist/` (built from `web/studio/`).

### Studio Agent

The right-hand **Agent** panel is a full tool-using assistant connected to Anthropic via a server-side proxy (`POST /api/agent/chat`). The API key is never stored in the browser.

**Setup:**

1. Open Studio and click the gear icon in the header.
2. Enter your Anthropic API key and choose a model.
3. Settings are saved to `~/.choreo/studio-settings.json` (mode `0600`).

**Capabilities:**

- Autonomously create and edit flow YAML files via tools (`write_flow`, `read_flow`, `list_flows`).
- **Explore-then-author:** `get_app_map`, `observe_screen`, `perform_step`, and `get_recorded_steps` let the agent walk the app on device before writing flows.
- **Persistent app discovery** saved to `.choreo/apps/{appId}.yaml` — screens, elements, navigation edges, and proven paths. Cached screens skip screenshots to save tokens.
- Read live device context and UI tree (`get_device_context`, `get_ui_tree`) when a device is attached.
- Validate YAML before saving (`validate_flow`).
- Request flow runs via `run_flow` — **you confirm in the UI** before execution; the agent waits and receives step results.
- Exploration actions run automatically; only full flow runs require confirmation.
- Stream tool activity and text in the Agent panel; created files open automatically in the editor.

**Agent tools (device exploration):**

| Tool | Purpose |
|------|---------|
| `get_app_map` | Load compact cached discovery from `.choreo/apps/` |
| `observe_screen` | Screenshot + hierarchy, or cached compact data if screen known |
| `perform_step` | Execute one Maestro step on device (auto) |
| `get_recorded_steps` | Steps performed this session |

**Endpoints:**

| Method | Path | Purpose |
|--------|------|---------|
| POST | `/api/agent/chat` | SSE agent loop (typed events: text, tool_start, tool_result, file_open, confirm_run, run_started, step_recorded, done) |
| POST | `/api/agent/confirm` | Approve or skip a pending `run_flow` confirmation |

**Security:** Studio binds to `127.0.0.1` by default. Do not expose it on a public network — the server has no authentication.

**Rebuild UI after frontend changes:**

```bash
cd web/studio && npm run build
```
