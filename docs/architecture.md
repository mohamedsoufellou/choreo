# Architecture

Choreo is a single Go binary that runs Maestro YAML flows against mobile and
web targets. The codebase follows standard Go layout: a thin `cmd/` entry
point, reusable libraries in `pkg/`, and application wiring in `internal/`.

## Layer diagram

```
┌─────────────────────────────────────────────────────────────────────────┐
│  cmd/choreo/main.go          CLI entry (calls internal/cli)             │
└───────────────────────────────────┬─────────────────────────────────────┘
                                    │
┌───────────────────────────────────▼─────────────────────────────────────┐
│  internal/cli                 Commands: test, studio, schedule, wda, …      │
│  internal/studio              Studio HTTP server, agent, UX exploration   │
│  internal/notify              Slack/Teams/webhook notifications           │
│  internal/schedule            Scheduled flow runs                         │
│  internal/securityscan        Runtime security findings                   │
│  internal/visualregression    Baseline screenshot comparison              │
└───────────────────────────────────┬─────────────────────────────────────┘
                                    │ uses
┌───────────────────────────────────▼─────────────────────────────────────┐
│  pkg/ (public, importable libraries)                                    │
│  ├── flow          YAML parsing, step types, selectors                  │
│  ├── executor      Flow runner orchestration                            │
│  ├── core          Driver interface, results, artifacts                 │
│  ├── driver/*      Platform backends (uiautomator2, wda, cdp, appium…)  │
│  ├── uia2client    UIAutomator2 HTTP protocol client                    │
│  ├── report        JSON / HTML / JUnit report generation                │
│  ├── config        CHOREO_HOME resolution                               │
│  ├── device        Android device helpers                               │
│  ├── maestro       Maestro compatibility adapters                       │
│  └── …             emulator, flutter, jsengine, validator, cloud        │
└───────────────────────────────────┬─────────────────────────────────────┘
                                    │ talks to
┌───────────────────────────────────▼─────────────────────────────────────┐
│  Devices & runtimes                                                     │
│  Android (ADB + UIAutomator2 / DeviceLab) · iOS (WDA) · Web (Chrome CDP)│
└─────────────────────────────────────────────────────────────────────────┘
```

## Execution flow

```
  flow.yaml
      │
      ▼
  pkg/flow (parse)
      │
      ▼
  pkg/executor (orchestrate steps, callbacks, parallel runs)
      │
      ▼
  pkg/core.Driver (interface)
      │
      ├── pkg/driver/uiautomator2  ──► pkg/uia2client
      ├── pkg/driver/devicelab
      ├── pkg/driver/wda
      ├── pkg/driver/browser/cdp
      └── pkg/driver/appium
      │
      ▼
  pkg/report (SuiteResult → JSON / HTML / JUnit)
```

## `pkg/` vs `internal/`

| Area | Location | Purpose |
|------|----------|---------|
| **Public API** | `pkg/*` | Stable(ish) libraries: flow parsing, drivers, executor, reports. Safe for external importers and tests. |
| **Application** | `internal/*` | CLI wiring, Studio server, notifications, scheduling — not intended as a public Go API. |
| **Entry point** | `cmd/choreo` | `main()` only; delegates to `internal/cli`. |

Go enforces that code under `internal/` cannot be imported by modules outside
this repository tree.

## Studio frontend

The Studio UI lives in `web/studio/` (React + Vite + TypeScript). `make
studio-frontend` builds into `internal/studio/assets/dist/`, which is embedded via
`internal/studio/assets` and served by `internal/studio/server.go`.

## Key packages

| Package | Role |
|---------|------|
| `pkg/flow` | Maestro YAML → typed steps |
| `pkg/executor` | Runs flows, handles parallelism and hooks |
| `pkg/core` | `Driver` interface, step results, status model |
| `pkg/uia2client` | Low-level UIAutomator2 HTTP client used by `pkg/driver/uiautomator2` |
| `pkg/driver/*` | Platform-specific command implementations |
| `internal/cli` | urfave/cli commands and flags |
| `internal/studio` | Local web UI, agent loop, device attach, UX audit |

## Adding code

- **New driver:** implement `pkg/core.Driver` under `pkg/driver/<name>/`, wire
  in `internal/cli/test.go`.
- **New step type:** extend `pkg/flow`, then handle in each relevant driver.
- **Studio feature:** backend in `internal/studio/`, UI in `web/studio/src/`.

See [DEVELOPER.md](../DEVELOPER.md) for step-by-step guides.
