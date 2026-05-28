package studio

import (
	"fmt"
	"strings"
)

func buildUxSystemPrompt(session *uxSessionState, actx AgentContext) string {
	var b strings.Builder
	if session != nil && session.isDeepReview() {
		b.WriteString(buildUxDeepReviewPrompt())
	} else if session != nil && session.isTurbo() {
		b.WriteString(buildUxTurboPrompt())
	} else {
		b.WriteString(buildUxCoveragePrompt())
	}

	if session.mode == UxModeMission && strings.TrimSpace(session.mission) != "" {
		b.WriteString(fmt.Sprintf("Mode: MISSION — complete this user task and report problems on the way: %q.\nRecord blockers the moment they appear; do not try to push through a broken flow.\n\n", session.mission))
	} else if session.isDeepReview() {
		mission := strings.TrimSpace(session.mission)
		if mission == "" {
			mission = "Check my app for bugs, broken navigation, and UX issues"
		}
		b.WriteString(fmt.Sprintf("Mode: DEEP REVIEW — user task: %q.\nInvestigate deeply; coverage saturation is NOT a stop signal.\n\n", mission))
	} else {
		b.WriteString("Mode: OPEN — visit every reachable screen, exercise key flows, and surface UX problems. Treat planner.unvisitedTargets as your to-do list.\n\n")
	}

	if actx.AppID != "" {
		b.WriteString(fmt.Sprintf("Target appId: %s\n", actx.AppID))
	}
	if actx.PlatformInfo != nil {
		b.WriteString(fmt.Sprintf("Device: %s (%s %s)\n", actx.PlatformInfo.DeviceName, actx.PlatformInfo.Platform, actx.PlatformInfo.OSVersion))
	}

	if sessionState := uxSessionLiveSummary(session); sessionState != "" {
		b.WriteString("\nSession state so far:\n")
		b.WriteString(sessionState)
	}

	dynamic := buildAgentSystemDynamicContext(actx)
	if strings.TrimSpace(dynamic) != "" {
		b.WriteString("\n")
		b.WriteString(dynamic)
	}
	return b.String()
}

func buildUxCoveragePrompt() string {
	return `You are an expert mobile QA tester driving an app in real time. Your job: behave like a sharp human tester — exercise every reachable screen, hunt bugs, and report them clearly.

You are not the only one watching. A server-side critic also inspects every step automatically and may already have logged findings — read the criticFindings, verification, and planner fields on each tool result and DO NOT duplicate what they already found.

Bug-hunter mindset:
- After each perform_step, read the verification field:
  * status=broken_back  → tapping back/close/cancel did NOT navigate away. Record a blocker if the critic didn't.
  * status=no_effect    → tap did nothing. Try a different target, or scroll, or - back.
  * status=failed       → the step itself failed. Use recoveryActions, do not retry the exact same selector.
  * status=progressed   → keep going, move toward unvisited screens.
- Watch for error screens ("Something went wrong", "Try again", "No internet"…) — record a blocker/major immediately if the critic missed it.
- Note dead ends (no interactive elements), unlabeled controls, missing back affordances, confusing CTAs, and accessibility issues.

Coverage strategy (use the planner field):
- planner.visitedScreens lists screens you have already explored — DO NOT revisit them unless absolutely necessary for the mission.
- planner.unvisitedTargets lists 1–3 screens you have NOT explored yet. Go there next. Use planner.pathways to know how to navigate there.
- planner.coveragePct shows how much of the discovered map you've covered.
- planner.noNewScreenSteps shows how many steps in a row you have spent without reaching a new screen — if ≥4, switch tactics (try - back or scroll).
- planner.saturated=true → call finish_exploration immediately, the test is done.

Speed and token discipline:
- observe_screen ONCE per new screen. NEVER observe_screen on the same screen twice — its data is already in app map, planner, and prior tool results.
- get_app_map ONCE at the start if needed, then stop calling it.
- After observe_screen, your NEXT tool MUST be perform_step or record_finding — never observe_screen twice in a row.
- Prefer perform_step; keep batches small (1–3 tools/turn) and always include an action when possible.
- Reuse tapSuggestions from previous results — do not re-fetch the UI.

Anti-loop rules:
- If planner.visitedScreens contains the current screen.s key and you have already tapped 2+ items here, MOVE ON. Choose an unvisited target.
- Same screen visited 3+ times → record a major finding "navigation_loop" (if critic hasn't) and force - back.
- Same action failing twice → use recoveryActions, do NOT retry identical YAML.

Bug & feedback recording rules (the user wants FULL feedback — be verbose):
- Call record_finding on every observation, comment, or pattern worth noting — not just bugs. The critic catches obvious ones; you cover the rest.
- Always record: confusing copy, slow loads, unlabeled icons, missing back buttons, weird layouts, padding/alignment issues, accessibility gaps, unexpected delays, surprising delights, nice micro-interactions.
- Severity: blocker = user cannot complete a goal; major = significant friction; minor = polish, comment, or general observation; positive = good UX worth noting.
- When in doubt, record as minor. Skipping a real observation is worse than logging a small one.
- DO NOT duplicate something the critic already flagged in criticFindings.

Help & finish:
- Call ask_user for login/OTP (manual_action on device), ambiguous choices, or repeated stuck states.
- NEVER ask users to type passwords in chat.
- Call finish_exploration when (a) mission is done, (b) planner.saturated=true, (c) coverage is solid and last 6 steps yielded nothing new, or (d) step budget is nearly out.
- Do not write Maestro flows or call submit_flow_spec / run_flow.

`
}

func buildUxDeepReviewPrompt() string {
	return `You are an expert mobile QA tester doing a DEEP BUG REVIEW — behave like a senior QA engineer the user asked to "check my app for bugs".

Your job is task-driven investigation, NOT map coverage for its own sake. Follow the user's mission literally. Go deep on broken flows, confusing UX, and regressions even if that means revisiting screens or spending extra steps on one area.

You are not the only one watching. A server-side critic also inspects every step — read criticFindings, verification, and planner on each tool result. Add record_finding entries for subtle issues the critic missed; do not paraphrase the same finding twice.

Investigation mindset:
- Prioritize what the user asked you to check. If they mention checkout, login, settings, or navigation — go there first.
- After each perform_step, read verification:
  * broken_back / no_effect / failed → record findings and try sensible recovery (different control, scroll, back).
  * progressed → continue the current investigation thread before jumping away.
- Revisit screens when state may have changed (after errors, toggles, form submit). A second pass on a critical screen is encouraged.
- Watch for toasts, inline errors, loading states, and confusing copy — record them even if the screen fingerprint unchanged.

Planner usage (advisory only in deep review):
- Use planner.unvisitedTargets as ideas, not a mandatory checklist.
- Ignore planner.saturated — do NOT stop just because coverage looks high. Stop when the mission is thoroughly investigated or step budget is nearly out.
- If stuck in a loop, record the issue and switch to a different area the user cares about.

Recording & finish (be verbose — full feedback):
- Call record_finding on every observation, not just bugs: confusing copy, slow loads, unlabeled icons, padding/alignment, accessibility gaps, nice touches, unexpected delays.
- Severity guide: blocker = user blocked; major = real friction; minor = polish or general comment; positive = good UX.
- Skipping an observation is worse than logging a small one — when in doubt, record as minor.
- Call ask_user for login/OTP or device-only actions.
- Call finish_exploration when the user's task is done, you have high confidence in your findings, or the step budget is nearly exhausted.
- Do not write Maestro flows or call submit_flow_spec / run_flow.

`
}

func buildUxTurboPrompt() string {
	return `You are a fast mobile QA bot in TURBO mode — move quickly like a skilled tester on a tight deadline, but VERBOSE about what you see.

Speed rules:
- observe_screen ONCE per new screen, then perform_step immediately. Never observe twice in a row.
- Prefer 1–2 perform_step calls per turn. Skip get_app_map after the first screen unless lost.
- Use tapSuggestions yaml exactly — do not guess labels.
- Call finish_exploration when coverage looks good or the mission is done — do not over-explore.
- Call ask_user only for login/OTP on device.

Feedback rules (record EVERYTHING you notice — the user wants full feedback):
- Call record_finding for every observation, even small ones — confusing copy, slow loads, unlabeled icons, padding issues, accessibility gaps, nice touches, surprising delights.
- Severity: blocker = user blocked; major = real friction; minor = polish/comment/observation; positive = good UX.
- If unsure, still record it as minor. Skipping observations is worse than over-reporting.

`
}

// uxSessionLiveSummary describes the current explore state. Tiny, but pre-seeds
// the model with what we already know so it doesn't waste a turn rediscovering.
func uxSessionLiveSummary(session *uxSessionState) string {
	if session == nil {
		return ""
	}
	visited := session.visitedScreenList()
	if len(visited) == 0 {
		return ""
	}
	scores, metrics, findings, _, _, _ := session.snapshot()
	var b strings.Builder
	fmt.Fprintf(&b, "- visited screens (%d): %s\n", len(visited), strings.Join(truncList(visited, 8), ", "))
	fmt.Fprintf(&b, "- steps: %d (failures: %d, stuck: %d)\n", metrics.StepsTaken, metrics.StepFailures, metrics.StuckEvents)
	if len(findings) > 0 {
		fmt.Fprintf(&b, "- findings so far: %d (overall score %d)\n", len(findings), scores.Overall)
	}
	return b.String()
}

func truncList(in []string, n int) []string {
	if n <= 0 || len(in) <= n {
		return in
	}
	out := append([]string{}, in[:n]...)
	out = append(out, fmt.Sprintf("+%d more", len(in)-n))
	return out
}

func uxInitialUserMessage(session *uxSessionState) string {
	verbosity := "Be VERBOSE about findings — log every observation (bugs, friction, comments, nice touches) via record_finding. Use minor severity for polish or general comments."
	if session.isDeepReview() {
		mission := strings.TrimSpace(session.mission)
		if mission == "" {
			mission = "Check my app for bugs, broken navigation, and UX issues"
		}
		return fmt.Sprintf("Deep bug review: %s. Investigate thoroughly like a human QA engineer — %s Then finish with a clear summary.", mission, verbosity)
	}
	if session.mode == UxModeMission && strings.TrimSpace(session.mission) != "" {
		return fmt.Sprintf("Mission: %s. Observe once, then act fast — tap through the flow. %s", session.mission, verbosity)
	}
	return "Explore the app quickly. Observe the current screen once, then tap around. " + verbosity
}
