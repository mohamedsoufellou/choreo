package schedule

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"golang.org/x/term"
)

// ANSI escape sequences used by the TUI renderer.
const (
	ansiReset  = "\033[0m"
	ansiBold   = "\033[1m"
	ansiDim    = "\033[2m"
	ansiGreen  = "\033[32m"
	ansiRed    = "\033[31m"
	ansiYellow = "\033[33m"
	ansiCyan   = "\033[36m"

	clearScreen = "\033[2J\033[H"
	hideCursor  = "\033[?25l"
	showCursor  = "\033[?25h"
)

// Arrow key byte sequences (ESC [ A/B).
const (
	arrowUp   byte = 65
	arrowDown byte = 66
)

// TUI renders an interactive dashboard for the Scheduler.
type TUI struct {
	sched  *Scheduler
	cursor int
	fd     int
}

// NewTUI creates a new TUI for the given Scheduler.
func NewTUI(s *Scheduler) *TUI {
	return &TUI{sched: s, fd: int(os.Stdin.Fd())}
}

// Run starts the interactive TUI. Blocks until the user quits or ctx is cancelled.
// Falls back to RunDaemon when stdout is not a TTY (e.g. piped output).
func (t *TUI) Run(ctx context.Context) error {
	if !term.IsTerminal(t.fd) {
		return t.sched.RunDaemon(ctx)
	}

	origState, err := term.MakeRaw(t.fd)
	if err != nil {
		// Cannot enter raw mode — fall back to daemon.
		return t.sched.RunDaemon(ctx)
	}

	defer func() {
		term.Restore(t.fd, origState) //nolint:errcheck
		fmt.Print(showCursor)
		fmt.Print(clearScreen)
	}()

	fmt.Print(hideCursor)

	// Background goroutine: fire scheduled entries every 15s.
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				t.sched.tick(ctx)
			}
		}
	}()

	// Key reader: single goroutine owns os.Stdin reads.
	keyCh := make(chan []byte, 8)
	go func() {
		buf := make([]byte, 4)
		for {
			n, err := os.Stdin.Read(buf)
			if err != nil || n == 0 {
				return
			}
			b := make([]byte, n)
			copy(b, buf[:n])
			select {
			case keyCh <- b:
			case <-ctx.Done():
				return
			}
		}
	}()

	// Refresh ticker — redraws the table every second (countdown timers).
	refresh := time.NewTicker(time.Second)
	defer refresh.Stop()

	t.render()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-refresh.C:
			t.render()
		case keys := <-keyCh:
			if quit := t.handleKeys(ctx, keys, origState, keyCh); quit {
				return nil
			}
			t.render()
		}
	}
}

// handleKeys processes a raw keypress and returns true when the user wants to quit.
func (t *TUI) handleKeys(ctx context.Context, keys []byte, origState *term.State, keyCh <-chan []byte) bool {
	entries := t.sched.Entries()

	switch {
	case keys[0] == 'q' || keys[0] == 3: // q or Ctrl+C
		return true

	case keys[0] == 'j' || (len(keys) >= 3 && keys[1] == '[' && keys[2] == arrowDown):
		if t.cursor < len(entries)-1 {
			t.cursor++
		}

	case keys[0] == 'k' || (len(keys) >= 3 && keys[1] == '[' && keys[2] == arrowUp):
		if t.cursor > 0 {
			t.cursor--
		}

	case keys[0] == 'r' || keys[0] == 13: // r or Enter
		if len(entries) > 0 && t.cursor < len(entries) {
			t.runSelected(ctx, entries[t.cursor], origState, keyCh)
		}
	}
	return false
}

// runSelected temporarily restores normal terminal mode, runs the flow with full
// streaming output, then re-enters raw mode before returning to the dashboard.
func (t *TUI) runSelected(ctx context.Context, entry ScheduleEntry, origState *term.State, keyCh <-chan []byte) {
	// 1. Restore normal (cooked) terminal so flow output renders correctly.
	term.Restore(t.fd, origState) //nolint:errcheck
	fmt.Print(showCursor)
	fmt.Print(clearScreen)

	fmt.Printf("\n  %s%s● Running:%s %s%s\n", ansiBold, ansiCyan, ansiReset, entry.Name, ansiReset)
	if entry.FlowPath != "" {
		fmt.Printf("  %sflow: %s%s\n", ansiDim, entry.FlowPath, ansiReset)
	}
	if entry.Platform != "" {
		fmt.Printf("  %splatform: %s%s\n", ansiDim, entry.Platform, ansiReset)
	}
	fmt.Println()

	// 2. Run the flow; output streams to the terminal.
	passed := t.sched.RunEntry(ctx, entry)

	// 3. Show result summary.
	fmt.Println()
	if passed {
		fmt.Printf("  %s%s✓ Passed%s\n", ansiBold, ansiGreen, ansiReset)
	} else {
		fmt.Printf("  %s%s✗ Failed%s\n", ansiBold, ansiRed, ansiReset)
	}

	// 4. Go back to raw mode so the "press any key" works as a single keypress.
	_, _ = term.MakeRaw(t.fd)
	fmt.Print(hideCursor)

	fmt.Printf("\n  %sPress any key to return to dashboard...%s", ansiDim, ansiReset)

	// 5. Consume one keypress from the shared channel (goroutine is back in raw mode).
	select {
	case <-keyCh:
	case <-ctx.Done():
	case <-time.After(30 * time.Second):
	}
}

// render clears the screen and redraws the full dashboard.
func (t *TUI) render() {
	entries := t.sched.Entries()

	var sb strings.Builder
	sb.WriteString(clearScreen)

	// Header
	sb.WriteString(fmt.Sprintf("\n  %s%schoreo · schedule%s", ansiBold, ansiCyan, ansiReset))
	if len(entries) > 0 {
		sb.WriteString(fmt.Sprintf("  %s%d flows%s", ansiDim, len(entries), ansiReset))
	}
	sb.WriteString("\n\n")

	if len(entries) == 0 {
		sb.WriteString("  No flows found. Add .yaml flow files or create a schedule.yaml.\n")
		sb.WriteString(fmt.Sprintf("\n  %s[q]%s quit\n", ansiBold, ansiReset))
		fmt.Print(sb.String())
		return
	}

	// Column header
	sb.WriteString(fmt.Sprintf("  %-28s  %-34s  %-8s  %s\n",
		"Name", "Flow", "Every", "Status"))
	sb.WriteString(fmt.Sprintf("  %s%s%s\n", ansiDim, strings.Repeat("─", 82), ansiReset))

	for i, e := range entries {
		state := t.sched.State(e.Name)

		// Cursor indicator
		prefix := "  "
		nameColor := ""
		if i == t.cursor {
			prefix = fmt.Sprintf("  %s▶%s", ansiCyan, ansiReset)
			nameColor = ansiBold
		}

		// Name (truncated)
		name := e.Name
		if len(name) > 27 {
			name = name[:24] + "..."
		}

		// Flow path (truncated)
		flowPath := e.FlowPath
		if len(flowPath) > 33 {
			flowPath = "..." + flowPath[len(flowPath)-30:]
		}

		// Schedule interval
		schedStr := fmt.Sprintf("%s—%s", ansiDim, ansiReset)
		if e.Interval > 0 {
			schedStr = ansiCyan + FormatInterval(e.Interval) + ansiReset
		}

		// Status + timing
		statusStr := renderStatus(state)

		sb.WriteString(fmt.Sprintf("%s %s%-28s%s  %-34s  %-8s  %s\n",
			prefix, nameColor, name, ansiReset, flowPath, schedStr, statusStr))
	}

	sb.WriteString("\n")
	sb.WriteString(fmt.Sprintf("  %s%s%s\n", ansiDim, strings.Repeat("─", 82), ansiReset))
	sb.WriteString(fmt.Sprintf("  %s[↑↓ / jk]%s navigate   %s[r / ↵]%s run   %s[q]%s quit\n",
		ansiBold, ansiReset, ansiBold, ansiReset, ansiBold, ansiReset))

	fmt.Print(sb.String())
}

// renderStatus builds the status+timing column for one entry.
func renderStatus(state *EntryState) string {
	var icon, lastStr, nextStr string

	switch state.Status {
	case StatusPass:
		icon = ansiGreen + "✓" + ansiReset
	case StatusFail:
		icon = ansiRed + "✗" + ansiReset
	case StatusRunning:
		icon = ansiYellow + "⏳" + ansiReset
	default:
		icon = ansiDim + "—" + ansiReset
	}

	if !state.LastRun.IsZero() {
		lastStr = "  " + FormatAgo(time.Since(state.LastRun)) + " ago"
	}
	if !state.NextRun.IsZero() && state.Status != StatusRunning {
		nextStr = fmt.Sprintf("  %snext %s%s", ansiDim, FormatNextRun(state.NextRun), ansiReset)
	}

	return icon + lastStr + nextStr
}
