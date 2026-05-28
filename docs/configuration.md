# Configuration

Choreo is configured via CLI flags, environment variables, and optional config
files under the home directory.

## Home directory

Resolution order (`pkg/config/home.go`):

1. **`CHOREO_HOME`** — preferred home for drivers, cache, Studio settings
2. **`MAESTRO_RUNNER_HOME`** — legacy alias for the same layout
3. Parent of the binary when installed as `<home>/bin/choreo`
4. Current working directory (development fallback)

Typical layout:

```
$CHOREO_HOME/
├── bin/choreo
├── cache/
├── drivers/
├── studio-settings.json
├── notifications.json
└── baselines/          # visual regression baselines
```

## `CHOREO_*` environment variables

| Variable | Default | Description |
|----------|---------|-------------|
| `CHOREO_HOME` | (see above) | Root directory for drivers, cache, and Studio data |
| `CHOREO_AGENT_MAX_ITERATIONS` | `64` | Max tool-loop iterations for the Studio agent |
| `CHOREO_AGENT_MAX_EXPLORE_STEPS` | `30` | Max on-device exploration steps per agent session |
| `CHOREO_UX_MAX_EXPLORE_STEPS` | (falls back to agent limit) | UX exploration step budget |
| `CHOREO_AGENT_PROMPT_CACHE` | off | Set to `true` to enable agent prompt caching |
| `CHOREO_AGENT_STREAM` | off | Set to `true` to stream agent responses |
| `CHOREO_AGENT_STEP_TIMEOUT_MS` | driver default | Timeout for single agent `perform_step` calls |
| `CHOREO_UX_MAX_SCREENSHOTS` | internal default | Cap screenshots sent to UX/agent models |

Studio also stores API keys and model preferences in
`$CHOREO_HOME/studio-settings.json` (not via env vars).

## `MAESTRO_*` environment variables

Maestro-compatible names are supported on CLI flags for backward compatibility.

### Global / test runner

| Variable | CLI flag | Description |
|----------|----------|-------------|
| `MAESTRO_PLATFORM` | `--platform` | Target platform: `android`, `ios`, `web` |
| `MAESTRO_DEVICE` | `--device` | Device UDID or name (comma-separated) |
| `MAESTRO_DRIVER` | `--driver` | Driver: `uiautomator2`, `devicelab`, `appium`, … |
| `MAESTRO_VERBOSE` | `--verbose` | Verbose logging |
| `MAESTRO_APP_FILE` | `--app-file` | APK / IPA / app bundle to install |
| `MAESTRO_NO_APP_INSTALL` | `--no-app-install` | Skip app install |
| `MAESTRO_NO_DRIVER_INSTALL` | `--no-driver-install` | Skip driver install |
| `MAESTRO_ENV_FILE` | `--env-file` | Dotenv file for flow `${}` substitution |
| `MAESTRO_BROWSER` | `--browser` | Web browser executable (web platform) |
| `MAESTRO_USER_DATA_DIR` | `--user-data-dir` | Persistent Chrome profile directory |
| `MAESTRO_WAIT_FOR_IDLE_TIMEOUT` | `--wait-for-idle-timeout` | Idle wait before commands (ms) |
| `MAESTRO_TYPING_FREQUENCY` | `--typing-frequency` | Delay between keystrokes (ms) |

### Device lifecycle

| Variable | CLI flag | Description |
|----------|----------|-------------|
| `MAESTRO_START_EMULATOR` | `--start-emulator` | AVD name to boot before tests |
| `MAESTRO_START_SIMULATOR` | `--start-simulator` | iOS simulator name or UDID |
| `MAESTRO_AUTO_START_EMULATOR` | `--auto-start-emulator` | Auto-start emulator/simulator when none connected |
| `MAESTRO_SHUTDOWN_AFTER` | `--shutdown-after` | Shut down started emulators/simulators after run |

### iOS / WDA

| Variable | CLI flag | Description |
|----------|----------|-------------|
| `MAESTRO_TEAM_ID` | `--team-id` | Apple Development Team ID (also `DEVELOPMENT_TEAM`) |
| `MAESTRO_WDA_BUNDLE_ID` | `--wda-bundle-id` | Custom WDA bundle identifier |
| `MAESTRO_RUNNER_IOS_INSTALLER` | — | iOS app installer backend (`zipconduit`, `devicectl`, …) |
| `MAESTRO_DRIVER_START_TIMEOUT` | `--driver-start-timeout` | Driver start timeout in seconds (0 = driver default) |

### Appium / cloud

| Variable | CLI flag | Description |
|----------|----------|-------------|
| `APPIUM_URL` | `--appium-url` | Appium server URL |
| `APPIUM_CAPS` | `--caps` | Path to capabilities JSON |

### Legacy home & debug

| Variable | Description |
|----------|-------------|
| `MAESTRO_RUNNER_HOME` | Legacy alias for `CHOREO_HOME` |
| `MAESTRO_CLOUD_DEBUG` | Set to `1` to enable cloud loopback debug proxy |
| `MAESTRO_LOOPBACK_OUT` | Directory for loopback capture output |

## Flow files

Flow-level settings (timeouts, tags, env) are declared in Maestro YAML headers
and `config.yaml` files. See [sample-flow.yaml](sample-flow.yaml) and
[DEVELOPER.md](../DEVELOPER.md).

## Related docs

- [README.md](../README.md) — install and quick start
- [architecture.md](architecture.md) — package layout
- [DEVELOPER.md](../DEVELOPER.md) — extending drivers and steps
