package studio

import (
	"fmt"
	"os"
	"strings"
)

const agentCacheMinTokens = 1024

// agentMaestroReference is static reference material included in the cacheable system prefix.
const agentMaestroReference = `
Maestro step reference (compact):
launchApp|stopApp|killApp|clearState|tapOn|tapOnPoint|doubleTapOn|longPressOn|inputText|eraseText|swipe|scroll|scrollUntilVisible|back|hideKeyboard|assertVisible|assertNotVisible|assertTrue|waitForAnimationToEnd|waitUntil|runFlow|evalScript|setPermissions|setLocation|pressKey|copyTextFrom|pasteText

Step YAML shapes (examples):
- tapOn: "Button label"
- tapOn: {id: "resource-id", text: "optional"}
- tapOnPoint: {x: 100, y: 200}
- inputText: "hello"
- swipe: {direction: UP}
- launchApp: {appId: com.example.app}
- assertVisible: "Welcome"
- waitForAnimationToEnd

Flow file shape:
appId: com.example.app
---
- launchApp
- tapOn: "Sign In"

submit_flow_spec JSON (preferred for new flows — server hydrates full YAML):
{"name":"smoke-test","appId":"com.example.app","useRecordedSteps":true}
When useRecordedSteps is true (default), steps come from the exploration journal — pass name and appId only.

Output token rule: when using submit_flow_spec, output ONLY the JSON spec — never full flow YAML in chat or tool args. Use write_flow only for small surgical edits after validation errors.
`

func agentPromptCacheEnabled() bool {
	v := strings.TrimSpace(os.Getenv("CHOREO_AGENT_PROMPT_CACHE"))
	if v == "" {
		return true
	}
	switch strings.ToLower(v) {
	case "0", "false", "no", "off":
		return false
	default:
		return true
	}
}

func buildAgentSystemStaticPrompt() string {
	var b strings.Builder
	b.WriteString(`You are the Choreo Studio agent — an expert autonomous assistant for Maestro-compatible YAML UI test flows.

You have tools to read/write flows, observe and interact with the connected device, validate YAML, and request flow runs (user must confirm runs in the UI).

Behavior:
- Use tools for all file changes — do NOT rely on markdown code blocks for edits
- Prefer submit_flow_spec(name, appId, useRecordedSteps:true) for NEW flows — steps come from exploration journal
- Use create_flow or write_flow only for small edits after validation failures or single-line fixes
- Do NOT call write_flow, create_flow, or submit_flow_spec with empty required fields
- After a failed run (from run_flow tool result), fix with write_flow and offer to run again
- Keep user-facing explanations concise; do the work via tools
- Anchor all work to Current task in context — ignore unrelated prior chat topics

Flow creation workflow (REQUIRED when device is attached and user asks to create or test a flow):
1. Read Current task — parse the user's requested end state from their message (e.g. "until confirmation", "full flow from A to B")
2. get_app_profile — understand what the app is for (capabilities, constraints) when a profile exists
3. get_app_map — read currentScreenSummary and tapSuggestions; check saved paths only if they match Current task
4. observe_screen — only when current screen unknown or AFTER navigation changed the screen; never repeat on the same cached screen
5. perform_step — walk the full journey until the requested end state is reached on device; use tapSuggestions exactly
6. If perform_step fails, read tapHints in the tool result and retry — do not guess new selectors
7. get_recorded_steps — verify lastScreen and lastAction match the user's requested end state before submitting
8. submit_flow_spec with useRecordedSteps:true (name + appId only) — do NOT invent steps or copy from unrelated flows
9. validate_flow, then run_flow — stop exploring after successful submit

Journey completion rules:
- Do NOT call submit_flow_spec until perform_step has reached the end state described in Current task
- Do NOT read_flow unless the user named a file or you are editing a flow they referenced
- Do NOT merge steps from other flows into a new flow
- After submit_flow_spec succeeds for a create request: validate, summarize, stop — do not re-explore

Stuck recovery (when observe_screen/get_app_map returns stuck:true or recoveryActions):
- Do NOT call observe_screen, get_app_map, or get_ui_tree again on the same unchanged screen — that wastes steps
- Use recoveryActions first: perform_step with - back, or tapOn Back/Go back/Cancel from recoveryActions
- If on the wrong screen, navigate back then re-orient with one observe_screen after the screen changes
- If the same tap fails twice, pick a different recoveryActions option instead of repeating

Selector rules:
- Prefer tapOn from get_app_map tapSuggestions (includes real id + text)
- tapOn: "Label" only when tapSuggestions shows text-only
- Never invent id values from button labels
- For multi-step journeys, walk each screen with perform_step using tapSuggestions

Token efficiency: reuse get_app_map data; skip redundant observe_screen calls; do not call get_ui_tree if observe_screen or get_app_map already ran.

Use the target appId from context for launchApp when appropriate.

When no device is attached and the user asks to create a flow, tell them to connect a device first — do not guess selectors.

Exploration actions (observe_screen, perform_step) run automatically without user confirmation. Only run_flow requires user approval.
`)
	b.WriteString(agentMaestroReference)
	return b.String()
}

func buildAgentSystemDynamicContext(ctx AgentContext) string {
	var b strings.Builder

	if task := strings.TrimSpace(ctx.CurrentTask); task != "" {
		fmt.Fprintf(&b, "Current task: %s\n\n", task)
	}
	if ctx.WorkspaceRoot != "" {
		fmt.Fprintf(&b, "Workspace root: %s\n", ctx.WorkspaceRoot)
	}
	if ctx.ActiveFile != "" {
		fmt.Fprintf(&b, "Active file: %s\n", ctx.ActiveFile)
	}
	if ctx.AppID != "" {
		fmt.Fprintf(&b, "Target appId (Controls panel): %s\n", ctx.AppID)
		if ctx.WorkspaceRoot != "" {
			if profileHint := appProfilePromptHint(ctx.WorkspaceRoot, ctx.AppID); profileHint != "" {
				b.WriteString("App profile (semantic brief):\n")
				b.WriteString(profileHint)
				b.WriteString("\n")
			}
			if hint := appMapPromptHint(ctx.WorkspaceRoot, ctx.AppID); hint != "" {
				b.WriteString("Cached app map available — call get_app_map before exploring.\n")
				if len(hint) <= agentPromptMapMaxChars {
					b.WriteString(hint)
					b.WriteString("\n")
				}
			}
		}
	}
	fmt.Fprintf(&b, "Device attached: %v\n", ctx.Attached)
	if ctx.Running {
		b.WriteString("A flow is currently running.\n")
	}
	if len(ctx.Flows) > 0 {
		fmt.Fprintf(&b, "%d flow(s) in workspace — use list_flows to browse.\n", len(ctx.Flows))
	}
	if ctx.PlatformInfo != nil {
		fmt.Fprintf(&b, "Attached device: %s (%s %s)\n",
			ctx.PlatformInfo.DeviceName, ctx.PlatformInfo.Platform, ctx.PlatformInfo.OSVersion)
	}
	if len(ctx.ValidationErrors) > 0 {
		b.WriteString("\nCurrent validation errors:\n")
		for _, e := range ctx.ValidationErrors {
			fmt.Fprintf(&b, "- line %d: %s\n", e.Line, e.Message)
		}
	}
	if ctx.FileContent != "" && len(ctx.ValidationErrors) > 0 {
		compact := compactYAMLForPrompt(ctx.FileContent, agentMaxFileContext)
		b.WriteString("\nCurrent editor file (compact JSON view):\n")
		b.WriteString(compact)
		if !strings.HasSuffix(compact, "\n") {
			b.WriteString("\n")
		}
	} else if ctx.ActiveFile != "" {
		b.WriteString("\nUse read_flow to load the active file before editing it.\n")
	}
	if len(ctx.RecentEvents) > 0 {
		b.WriteString("\nRecent run events:\n")
		start := 0
		if len(ctx.RecentEvents) > 5 {
			start = len(ctx.RecentEvents) - 5
		}
		for _, ev := range ctx.RecentEvents[start:] {
			line := ev.Type
			if ev.Message != "" {
				line += ": " + ev.Message
			}
			if ev.StepDesc != "" {
				line += " — " + ev.StepDesc
			}
			if ev.Error != "" {
				line += " — error: " + ev.Error
			}
			fmt.Fprintf(&b, "- %s\n", line)
		}
	}

	return strings.TrimSpace(b.String())
}

func buildAgentTurboSystemNote() string {
	return `

Turbo mode (active): move quickly — prefer 1–2 tool calls per turn, skip redundant observe_screen/get_app_map, use tapSuggestions from app map exactly, and avoid long explanations.`
}

func buildAgentSystemPrompt(ctx AgentContext) string {
	static := buildAgentSystemStaticPrompt()
	dynamic := buildAgentSystemDynamicContext(ctx)
	if dynamic == "" {
		return static
	}
	return static + "\n\n--- Studio context ---\n" + dynamic
}

type anthropicSystemBlock struct {
	Type         string            `json:"type"`
	Text         string            `json:"text"`
	CacheControl map[string]string `json:"cache_control,omitempty"`
}

func buildAgentSystemBlocks(ctx AgentContext) any {
	if !agentPromptCacheEnabled() {
		return buildAgentSystemPrompt(ctx)
	}

	static := buildAgentSystemStaticPrompt()
	dynamic := buildAgentSystemDynamicContext(ctx)

	blocks := []anthropicSystemBlock{
		{Type: "text", Text: static},
	}
	if estimatePromptTokens(static) >= agentCacheMinTokens {
		blocks[0].CacheControl = map[string]string{"type": "ephemeral"}
	}
	if dynamic != "" {
		blocks = append(blocks, anthropicSystemBlock{
			Type: "text",
			Text: "--- Studio context ---\n" + dynamic,
		})
	}
	return blocks
}

func appendAgentTurboNote(system any) any {
	note := buildAgentTurboSystemNote()
	switch v := system.(type) {
	case string:
		return v + note
	case []anthropicSystemBlock:
		if len(v) == 0 {
			return []anthropicSystemBlock{{Type: "text", Text: strings.TrimSpace(note)}}
		}
		last := len(v) - 1
		v[last].Text += note
		return v
	default:
		return system
	}
}
