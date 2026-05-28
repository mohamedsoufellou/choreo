# Design

## Overview

Choreo is a test runner that executes [Maestro](https://maestro.mobile.dev/) YAML flow files on multiple backends. It keeps the Maestro YAML format but replaces the execution engine with a pluggable, configurable architecture.

For the full layer diagram, package boundaries, and execution flow, see [docs/architecture.md](docs/architecture.md).

## Why not just use Maestro?

Maestro is excellent for authoring flows. Choreo targets teams that want:

- A **single Go binary** with no JVM dependency for the CLI
- **Direct driver access** (UIAutomator2, WDA, CDP) without Appium overhead when desired
- **Parallel execution** and rich reporting out of the box
- A **local Studio UI** with device mirroring and optional AI-assisted flow authoring
- **MCP integration** for LLM-driven device control

Choreo runs the same YAML — no migration required.

## Three independent parts

**1. YAML Parser** (`pkg/flow`) — Parses Maestro flow files into typed step structures.

**2. Driver** (`pkg/core`, `pkg/driver`) — Interface that all backends implement.

**3. Report** (`pkg/report`) — Consumes execution results and generates reports (JSON, HTML, JUnit, Allure).

See [DEVELOPER.md](DEVELOPER.md) for how to extend each layer.
