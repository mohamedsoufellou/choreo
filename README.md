<div align="center">

<img src="docs/images/choreo-logo.svg" alt="Choreo — AI-powered mobile app testing" width="680">

Works on **Android**, **iOS**, and **Web**. One small program. No Java required.

[![Watch the demo on YouTube](https://img.shields.io/badge/▶_Watch_the_demo-YouTube-red?style=for-the-badge&logo=youtube)](https://youtu.be/bVOx-LE69NM)
[![license](https://img.shields.io/badge/license-Apache_2.0-blue.svg?style=for-the-badge)](LICENSE)

</div>

---

## Watch it first (2 min)

This video shows everything: the app on your phone, the AI writing tests for you, and tests running automatically.

<a href="https://youtu.be/bVOx-LE69NM">
  <img src="docs/images/studio-preview.png" alt="Choreo Studio — AI testing your app on a live device. Click to watch the demo video." width="100%">
</a>

<p align="center"><strong>▶ <a href="https://youtu.be/bVOx-LE69NM">Watch the full demo on YouTube</a></strong></p>

---

## What does Choreo do? (in plain English)

Imagine you want to check that your app’s login screen works. You could tap through it yourself every time — or you write a short recipe like this:

```yaml
- launchApp
- tapOn: "Email"
- inputText: "user@example.com"
- tapOn: "Sign In"
- assertVisible: "Welcome"
```

Choreo reads that recipe and **runs it on a real phone, emulator, or browser** for you. If something breaks, you get a report with screenshots.

**That’s the basics.** But Choreo also has **AI built in**:

| Feature | What it means for you |
|---------|----------------------|
| **Studio + AI Agent** | Open a web page, connect your phone, and **tell the AI what to test**. It looks at your app, taps around, and **writes the test file for you**. |
| **MCP for Cursor / Claude** | Let **ChatGPT-style AI inside Cursor or Claude Desktop** control your emulator — tap, type, screenshot, run tests. |
| **UX Audit** | AI can explore your app and flag confusing screens or broken flows. |

You don’t *have* to use AI — plain test files work fine. But if you want help writing tests, it’s there.

---

## Get started in 3 steps

### 1. Install

You need [Go](https://go.dev/dl/) installed (1.25+).

```bash
git clone https://github.com/mohamedsoufellou/choreo.git
cd choreo
go build -o choreo ./cmd/choreo
```

Or install directly:

```bash
go install github.com/mohamedsoufellou/choreo/cmd/choreo@latest
```

### 2. Open Studio (easiest way to start)

```bash
./choreo studio
```

Your browser opens at **http://127.0.0.1:9080**.

1. Connect an Android emulator or iPhone simulator
2. You’ll see your phone screen live in the browser
3. Pick a test from the list, or open the **Agent** panel and describe what you want to test

### 3. Turn on AI (optional)

1. In Studio, click the **gear icon** (settings)
2. Paste an API key from [Anthropic](https://console.anthropic.com/) or [OpenRouter](https://openrouter.ai/)
3. Open the **Agent** panel and type something like: *“Write a login test for this app”*

The AI will look at your app on the device and create a test file for you.

---

## Run a test from the terminal

```bash
# Android (default) — change appId in the file first
./choreo test examples/flows/login.yaml

# iPhone simulator
./choreo test --platform ios examples/flows/login.yaml

# Website in Chrome
./choreo test --platform web examples/flows/navigation.yaml
```

Example test file (`examples/flows/login.yaml`):

```yaml
appId: com.example.app    # ← change this to your app's ID
---
- launchApp
- tapOn: "Email"
- inputText: "user@example.com"
- tapOn: "Password"
- inputText: "password123"
- tapOn: "Sign In"
- assertVisible: "Welcome"
```

More ready-made examples: [`examples/flows/`](examples/flows/)

---

## Use AI from Cursor or Claude Desktop

Choreo can plug into AI coding tools so the AI can **see and control your emulator**.

**Step 1** — start the server:

```bash
choreo mcp --platform android
```

**Step 2** — add this to `.cursor/mcp.json` (or Claude Desktop config):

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

Now you can ask things like *“take a screenshot of the emulator”* or *“tap the Login button”* and the AI does it.

---

## What you need on your computer

| You want to test… | You need… |
|-------------------|-----------|
| **Android app** | Android Studio emulator or a phone with USB debugging |
| **iPhone app** | Mac + Xcode + iPhone simulator |
| **Website** | Chrome (Choreo downloads it automatically the first time) |

---

## Main commands

| Command | What it does |
|---------|--------------|
| `choreo studio` | Open the visual UI + AI agent |
| `choreo test my-test.yaml` | Run one test file |
| `choreo test --parallel 3 tests/` | Run many tests at once |
| `choreo mcp` | Let AI tools control your device |
| `choreo validate my-test.yaml` | Check a test file for mistakes |

---

## FAQ

**Is this the same as Maestro?**  
Choreo runs the **same YAML test format** as [Maestro](https://maestro.mobile.dev/). Your existing test files should work. Choreo is a faster, standalone alternative with AI and a built-in Studio UI.

**Do I need AI?**  
No. You can write YAML files yourself and run them with `choreo test`. AI is optional.

**Is my API key safe?**  
Studio saves your key locally in `~/.choreo/studio-settings.json` on your machine only. It never leaves your computer except when calling the AI provider you chose.

**Does it cost money?**  
Choreo itself is free (Apache 2.0). AI features need your own API key from Anthropic or OpenRouter (they charge per use).

---

## More docs

- [DEVELOPER.md](DEVELOPER.md) — how the code works, for contributors
- [docs/configuration.md](docs/configuration.md) — all settings and env vars
- [CONTRIBUTING.md](CONTRIBUTING.md) — send a pull request

---

## License

Apache 2.0 — free to use, modify, and share. See [LICENSE](LICENSE).
