package studio

import (
	"fmt"
	"regexp"
	"strings"
)

// The critic runs every step server-side (NO LLM tokens). It scans the device
// state for high-confidence UX issues and emits findings directly. This is the
// fastest, cheapest way to make the App Tester smarter — every observation is
// a chance to catch a bug, without burning a single token.

type criticContext struct {
	screenKey           string
	currentFingerprint  string
	previousFingerprint string
	elements            []DiscoveredElement
	visitCount          int
	noNewScreenStreak   int
	lastIntent          string // "back", "tap", "input", "scroll", ...
	lastIntentTarget    string
	stepFailed          bool
	stepError           string
	stuckFailStreak     int
}

type criticFinding struct {
	Severity    UxFindingSeverity
	Category    string
	Description string
	DedupeKey   string
}

var (
	// Catch common "the app broke" copy in any locale-ish way. Lowercase only.
	errorScreenPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)something\s+went\s+wrong`),
		regexp.MustCompile(`(?i)an\s+error\s+(has\s+)?(occurred|happened)`),
		regexp.MustCompile(`(?i)unexpected\s+error`),
		regexp.MustCompile(`(?i)please\s+try\s+again\s+(later)?`),
		regexp.MustCompile(`(?i)couldn['']?t\s+(load|connect|reach)`),
		regexp.MustCompile(`(?i)failed\s+to\s+(load|connect|fetch|reach)`),
		regexp.MustCompile(`(?i)no\s+internet\s+(connection)?`),
		regexp.MustCompile(`(?i)check\s+your\s+(internet|connection|network)`),
		regexp.MustCompile(`(?i)server\s+(error|unavailable)`),
		regexp.MustCompile(`(?i)\b(503|500|502|504)\b`),
		regexp.MustCompile(`(?i)\bcrash(ed)?\b`),
		regexp.MustCompile(`(?i)application\s+(has\s+)?stopped`),
		regexp.MustCompile(`(?i)keeps\s+stopping`),
		regexp.MustCompile(`(?i)not\s+responding`),
	}

	// Patterns that indicate the user is being asked to recover.
	recoverableErrorPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)retry`),
		regexp.MustCompile(`(?i)reload`),
		regexp.MustCompile(`(?i)refresh`),
	}

	// Back-style intents that should leave the current screen.
	backIntents = map[string]bool{
		"back": true, "close": true, "cancel": true, "dismiss": true, "go back": true, "navigate up": true,
	}
)

// runCritic inspects the post-step (or post-observe) state and returns any
// findings the critic feels confident about. Each finding is keyed for dedupe
// so the same bug isn't logged 20 times while the bot bounces around.
func runCritic(ctx criticContext) []criticFinding {
	out := make([]criticFinding, 0, 4)

	out = append(out, detectErrorScreen(ctx)...)
	out = append(out, detectBrokenBack(ctx)...)
	out = append(out, detectFrozenAction(ctx)...)
	out = append(out, detectNavigationLoop(ctx)...)
	out = append(out, detectDeadEnd(ctx)...)
	out = append(out, detectUnlabeledControls(ctx)...)
	out = append(out, detectStuckFlow(ctx)...)
	out = append(out, detectStepFailure(ctx)...)

	return out
}

// detectErrorScreen flags screens that look like crash/error/network failures
// based on element text.
func detectErrorScreen(ctx criticContext) []criticFinding {
	if len(ctx.elements) == 0 {
		return nil
	}
	for _, el := range ctx.elements {
		text := strings.TrimSpace(el.Text)
		if text == "" {
			continue
		}
		lower := strings.ToLower(text)
		for _, pat := range errorScreenPatterns {
			if pat.MatchString(lower) {
				severity := UxSeverityMajor
				// Crash / app-stopped messages are app-killing — escalate.
				if strings.Contains(lower, "crash") || strings.Contains(lower, "stopped") || strings.Contains(lower, "not responding") {
					severity = UxSeverityBlocker
				}
				return []criticFinding{{
					Severity:    severity,
					Category:    "error_screen",
					Description: fmt.Sprintf("Error message visible on screen: %q. The user is likely blocked.", truncate(text, 100)),
					DedupeKey:   "error_screen|" + ctx.screenKey + "|" + truncate(lower, 40),
				}}
			}
		}
	}
	// Soft signal: a "Retry" / "Reload" button on a sparse screen often = a failed network call.
	if len(ctx.elements) <= 4 {
		for _, el := range ctx.elements {
			lower := strings.ToLower(strings.TrimSpace(el.Text))
			if lower == "" {
				continue
			}
			for _, pat := range recoverableErrorPatterns {
				if pat.MatchString(lower) {
					return []criticFinding{{
						Severity:    UxSeverityMajor,
						Category:    "recoverable_error",
						Description: fmt.Sprintf("Sparse screen with a %q action — looks like a failed load.", truncate(el.Text, 40)),
						DedupeKey:   "recoverable_error|" + ctx.screenKey,
					}}
				}
			}
		}
	}
	return nil
}

// detectBrokenBack flags a serious bug: the user said "back" / "close" / "cancel"
// but the screen fingerprint did not change. This is one of the worst UX bugs.
func detectBrokenBack(ctx criticContext) []criticFinding {
	if !backIntents[ctx.lastIntent] {
		return nil
	}
	if ctx.previousFingerprint == "" || ctx.currentFingerprint == "" {
		return nil
	}
	if ctx.previousFingerprint != ctx.currentFingerprint {
		return nil
	}
	if ctx.stepFailed {
		// A step that failed already gets its own finding.
		return nil
	}
	intent := ctx.lastIntent
	target := ctx.lastIntentTarget
	desc := fmt.Sprintf("%s did nothing — the screen did not change after pressing back/close/cancel.", strings.Title(intent))
	if target != "" {
		desc = fmt.Sprintf("Pressing %q did not navigate back — the screen looks identical.", truncate(target, 40))
	}
	return []criticFinding{{
		Severity:    UxSeverityBlocker,
		Category:    "back_button_broken",
		Description: desc,
		DedupeKey:   "back_broken|" + ctx.screenKey,
	}}
}

// detectFrozenAction flags non-back actions that left the screen identical and
// without a visible spinner. This catches "tap does nothing" bugs.
func detectFrozenAction(ctx criticContext) []criticFinding {
	if ctx.lastIntent == "" || backIntents[ctx.lastIntent] {
		return nil
	}
	if ctx.lastIntent == "scroll" || ctx.lastIntent == "swipe" {
		return nil
	}
	if ctx.previousFingerprint == "" || ctx.currentFingerprint == "" {
		return nil
	}
	if ctx.previousFingerprint != ctx.currentFingerprint {
		return nil
	}
	if ctx.stepFailed {
		return nil
	}
	// Skip when a spinner / loading indicator is visible — the action may be in-flight.
	for _, el := range ctx.elements {
		lower := strings.ToLower(el.Text + " " + el.ID + " " + el.Role)
		if strings.Contains(lower, "progress") ||
			strings.Contains(lower, "loading") ||
			strings.Contains(lower, "spinner") {
			return nil
		}
	}
	target := ctx.lastIntentTarget
	desc := fmt.Sprintf("%s seemed to do nothing — screen unchanged.", strings.Title(ctx.lastIntent))
	if target != "" {
		desc = fmt.Sprintf("Tapping %q did not visibly change the screen.", truncate(target, 40))
	}
	return []criticFinding{{
		Severity:    UxSeverityMajor,
		Category:    "no_effect",
		Description: desc,
		DedupeKey:   "no_effect|" + ctx.screenKey + "|" + ctx.lastIntent + "|" + truncate(target, 30),
	}}
}

// detectNavigationLoop flags screens revisited too many times.
func detectNavigationLoop(ctx criticContext) []criticFinding {
	if ctx.visitCount < 4 {
		return nil
	}
	return []criticFinding{{
		Severity:    UxSeverityMajor,
		Category:    "navigation_loop",
		Description: fmt.Sprintf("This screen has been visited %d times — the bot appears to be bouncing. Navigation may be confusing or circular.", ctx.visitCount),
		DedupeKey:   "loop|" + ctx.screenKey,
	}}
}

// detectDeadEnd flags screens with no actionable content.
func detectDeadEnd(ctx criticContext) []criticFinding {
	if ctx.screenKey == "" {
		return nil
	}
	actionable := 0
	for _, el := range ctx.elements {
		if strings.TrimSpace(el.Text) != "" || strings.TrimSpace(el.ID) != "" {
			actionable++
		}
	}
	if actionable > 1 {
		return nil
	}
	if actionable == 0 {
		return []criticFinding{{
			Severity:    UxSeverityMajor,
			Category:    "dead_end",
			Description: "No interactive elements visible — user can't go anywhere from here.",
			DedupeKey:   "dead_end|" + ctx.screenKey,
		}}
	}
	return nil
}

// detectUnlabeledControls flags screens where many controls lack a text label
// or accessibility id — a clarity / accessibility problem.
func detectUnlabeledControls(ctx criticContext) []criticFinding {
	if len(ctx.elements) < 6 {
		return nil
	}
	unlabeled := 0
	for _, el := range ctx.elements {
		text := strings.TrimSpace(el.Text)
		id := strings.TrimSpace(el.ID)
		if text == "" && id == "" {
			unlabeled++
		}
	}
	pct := float64(unlabeled) / float64(len(ctx.elements))
	if pct < 0.45 {
		return nil
	}
	return []criticFinding{{
		Severity:    UxSeverityMinor,
		Category:    "unlabeled_controls",
		Description: fmt.Sprintf("Roughly %.0f%% of controls on this screen have no visible label or accessibility id — confusing and bad for screen readers.", pct*100),
		DedupeKey:   "unlabeled|" + ctx.screenKey,
	}}
}

// detectStuckFlow flags long runs of "nothing new discovered".
func detectStuckFlow(ctx criticContext) []criticFinding {
	if ctx.noNewScreenStreak < 6 {
		return nil
	}
	return []criticFinding{{
		Severity:    UxSeverityMajor,
		Category:    "no_progress",
		Description: fmt.Sprintf("%d actions in a row without reaching a new screen — the flow has too much friction or is gated.", ctx.noNewScreenStreak),
		DedupeKey:   "no_progress|" + ctx.screenKey,
	}}
}

// detectStepFailure flags repeated failures of the same kind.
func detectStepFailure(ctx criticContext) []criticFinding {
	if ctx.stuckFailStreak < 3 || !ctx.stepFailed {
		return nil
	}
	target := ctx.lastIntentTarget
	desc := fmt.Sprintf("The same action failed %d times in a row — the target is missing or unreachable.", ctx.stuckFailStreak)
	if target != "" {
		desc = fmt.Sprintf("Action on %q failed %d times — selector likely wrong or element gated.", truncate(target, 40), ctx.stuckFailStreak)
	}
	if ctx.stepError != "" {
		desc += " Error: " + truncate(ctx.stepError, 80)
	}
	return []criticFinding{{
		Severity:    UxSeverityMajor,
		Category:    "repeated_failure",
		Description: desc,
		DedupeKey:   "repeated_failure|" + ctx.screenKey + "|" + truncate(target, 30),
	}}
}

// classifyStepIntent inspects a Maestro YAML step and returns a normalized intent
// + a target string (button text, id, direction, etc.). The critic uses this to
// reason about what should have happened.
func classifyStepIntent(yaml string) (string, string) {
	yaml = strings.TrimSpace(yaml)
	yaml = strings.TrimPrefix(yaml, "- ")
	lower := strings.ToLower(yaml)

	switch {
	case strings.HasPrefix(lower, "back"):
		return "back", ""
	case strings.HasPrefix(lower, "tapon"):
		target := extractTapTarget(yaml)
		lowerTarget := strings.ToLower(target)
		// User tapped a "back-like" button -> treat as back intent so we can
		// verify it actually navigated away.
		for intent := range backIntents {
			if lowerTarget == intent || strings.Contains(lowerTarget, intent) {
				return intent, target
			}
		}
		return "tap", target
	case strings.HasPrefix(lower, "inputtext"):
		return "input", extractAfterColon(yaml)
	case strings.HasPrefix(lower, "scroll"):
		return "scroll", ""
	case strings.HasPrefix(lower, "swipe"):
		return "swipe", ""
	case strings.HasPrefix(lower, "launchapp"):
		return "launch", ""
	case strings.HasPrefix(lower, "presskey"):
		return "key", extractAfterColon(yaml)
	default:
		return "other", ""
	}
}

func extractTapTarget(yaml string) string {
	idx := strings.Index(yaml, ":")
	if idx < 0 {
		return ""
	}
	val := strings.TrimSpace(yaml[idx+1:])
	val = strings.TrimPrefix(val, "{")
	val = strings.TrimSuffix(val, "}")
	// Try extracting text:"..." first.
	if m := regexp.MustCompile(`(?i)text\s*:\s*["']?([^"',}]+)`).FindStringSubmatch(val); len(m) > 1 {
		return strings.TrimSpace(m[1])
	}
	if m := regexp.MustCompile(`(?i)id\s*:\s*["']?([^"',}]+)`).FindStringSubmatch(val); len(m) > 1 {
		return strings.TrimSpace(m[1])
	}
	val = strings.Trim(val, `"' `)
	return val
}

func extractAfterColon(yaml string) string {
	if i := strings.Index(yaml, ":"); i >= 0 {
		return strings.TrimSpace(strings.Trim(yaml[i+1:], `"' `))
	}
	return ""
}
