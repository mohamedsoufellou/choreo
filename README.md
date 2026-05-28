<div align="center">

# Choreo

**Fast UI test automation for Android, iOS, Web, React Native, Flutter & Expo**

Single Go binary · runs **Maestro YAML** flows · no JVM for the CLI

[![Demo](https://img.shields.io/badge/▶_Watch_demo-YouTube-red?style=for-the-badge&logo=youtube)](https://youtu.be/bVOx-LE69NM)
[![license](https://img.shields.io/badge/license-Apache_2.0-blue.svg?style=for-the-badge)](LICENSE)
[![CI](https://github.com/mohamedsoufellou/choreo/actions/workflows/ci.yml/badge.svg)](https://github.com/mohamedsoufellou/choreo/actions/workflows/ci.yml)

[Quick start](#quick-start) · [Install](#install) · [Studio](#studio) · [Contributing](CONTRIBUTING.md)

</div>

---

## Demo

Watch Choreo in action — Studio UI, device mirroring, and flow execution:

**[https://youtu.be/bVOx-LE69NM](https://youtu.be/bVOx-LE69NM)**

[![Choreo demo](https://img.youtube.com/vi/bVOx-LE69NM/hqdefault.jpg)](https://youtu.be/bVOx-LE69NM)

---

## What is Choreo?

Choreo runs [Maestro](https://maestro.mobile.dev/) YAML flow files on real devices, emulators, simulators, and desktop browsers — from a single lightweight Go binary.

- **Maestro-compatible YAML** — `launchApp`, `tapOn`, `assertVisible`, and more
- **Multi-platform** — Android (UIAutomator2), iOS (WebDriverAgent), Web (Chrome CDP), Appium
- **Parallel runs** — HTML, JUnit, and Allure reports built in
- **Studio** — local web UI with live device mirror and flow editor
- **MCP server** — control emulators from Cursor or Claude Desktop

---

## Quick start

Requires **Go 1.25+** (see [`go.mod`](go.mod)).

```bash
git clone https://github.com/mohamedsoufellou/choreo.git
cd choreo
go build -o choreo ./cmd/choreo

# Run an example flow (customize appId in the YAML first)
./choreo test examples/flows/login.yaml
```

Platform-specific examples:

```bash
./choreo test --platform ios examples/flows/login.yaml
./choreo test --platform web examples/flows/navigation.yaml
./choreo test --parallel 2 examples/flows/
```

---

## Install

### Option 1 — Go install (recommended)

```bash
go install github.com/mohamedsoufellou/choreo/cmd/choreo@latest
```

### Option 2 — GitHub Releases

Download a prebuilt binary from [Releases](https://github.com/mohamedsoufellou/choreo/releases) (available after the first tagged release).

### Option 3 — Build from source

```bash
git clone https://github.com/mohamedsoufellou/choreo.git
cd choreo
go build -o choreo ./cmd/choreo
```

The Studio web UI is prebuilt in the repo — **no Node.js required** for a basic build.

To rebuild the Studio frontend after UI changes:

```bash
make build   # builds frontend + binary, installs to ~/.choreo/bin/
```

---

## Requirements

| Platform | Needs |
|----------|-------|
| **Android** | `adb`, emulator or device |
| **iOS** | Xcode command-line tools, simulator or device |
| **Web** | Chrome or Chromium (auto-downloaded on first run to `~/.choreo/browsers/`) |
| **Appium** | Appium server + `--driver appium --appium-url <url>` |

Maestro-compatible env vars are supported where mapped (`MAESTRO_PLATFORM`, `MAESTRO_DEVICE`, etc.). See [docs/configuration.md](docs/configuration.md).

---

## Commands

```bash
choreo test flow.yaml                    # run a flow
choreo test --parallel 3 flows/          # parallel execution
choreo studio                            # launch Studio UI (http://127.0.0.1:9080)
choreo mcp                               # MCP server for LLM device control
choreo validate flow.yaml                # validate flow syntax
```

---

## Example flow

```yaml
# examples/flows/login.yaml
appId: com.example.app
---
- launchApp
- tapOn: "Email"
- inputText: "user@example.com"
- tapOn: "Password"
- inputText: "password123"
- tapOn: "Sign In"
- assertVisible: "Welcome"
```

More examples in [`examples/flows/`](examples/flows/).

---

## Studio

Launch a local web UI with live device mirror, flow picker, and streaming step results:

```bash
choreo studio
# opens http://127.0.0.1:9080 by default
```

Attach a booted iOS simulator or Android emulator, pick a YAML flow, and run it from the browser. Optional AI agent panel requires an API key configured in Studio settings (`~/.choreo/studio-settings.json`).

---

## MCP server

Control local emulators from Cursor or Claude Desktop:

```bash
choreo mcp --platform android
```

Add to `.cursor/mcp.json`:

```json
{
  "mcpServers": {
    "choreo": {
      "command": "choreo",
      "args": ["mcp", "--platform", "android"]
    }
  }
}
```

See [DEVELOPER.md](DEVELOPER.md#mcp-server-llm-emulator-control) for the full tool list.

---

## Supported drivers

| Driver | Platform | When to use |
|--------|----------|-------------|
| **UIAutomator2** | Android | Default |
| **devicelab** | Android | `--driver devicelab` |
| **WDA** | iOS | With `--platform ios` |
| **Browser (CDP)** | Web | `--platform web` |
| **Appium** | Android / iOS | `--driver appium` |

---

## Documentation

| Doc | Description |
|-----|-------------|
| [DEVELOPER.md](DEVELOPER.md) | Architecture, packages, how to add drivers/steps |
| [docs/architecture.md](docs/architecture.md) | Layer diagram and execution flow |
| [docs/configuration.md](docs/configuration.md) | Env vars and home directory layout |
| [CONTRIBUTING.md](CONTRIBUTING.md) | How to contribute |
| [SECURITY.md](SECURITY.md) | Reporting vulnerabilities |

---

## License

Apache License 2.0 — see [LICENSE](LICENSE).
