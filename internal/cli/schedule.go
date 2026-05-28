package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/mohamedsoufellou/choreo/internal/schedule"
	"github.com/urfave/cli/v2"
)

var scheduleCommand = &cli.Command{
	Name:    "schedule",
	Aliases: []string{"sched"},
	Usage:   "Interactive flow scheduler — run flows on a cron or on demand",
	Description: `Launch an interactive dashboard showing all your flows, their schedule,
and last run status. Navigate with arrow keys, press r to run a flow.

schedule.yaml example:
  schedules:
    - name: Hourly Smoke
      flow: flows/smoke.yaml
      every: 1h          # also: @hourly, @daily, @weekly, 30m, 6h
      platform: android
    - name: Daily Checkout
      flow: flows/checkout.yaml
      every: 24h
      platform: ios

Intervals: 30m, 1h, 6h, 24h, @hourly, @daily, @weekly, @monthly

Examples:
  choreo schedule                  # open interactive dashboard
  choreo schedule run "smoke"      # run a flow by name once
  choreo schedule list             # print all flows and their schedule
  choreo schedule daemon           # headless cron mode (no TUI)`,
	Action: runScheduleTUI,
	Subcommands: []*cli.Command{
		{
			Name:      "run",
			Usage:     "Run a scheduled flow by name (non-interactively)",
			ArgsUsage: "<name>",
			Action:    runScheduleEntry,
		},
		{
			Name:   "list",
			Usage:  "Print all flows and their schedule",
			Action: runScheduleList,
		},
		{
			Name:   "daemon",
			Usage:  "Run the scheduler in headless daemon mode (no TUI)",
			Action: runScheduleDaemon,
		},
	},
}

// schedStatePath returns the path to the persistent state JSON file.
func schedStatePath() string {
	wd, _ := os.Getwd()
	return filepath.Join(wd, ".choreo", "schedule-state.json")
}

// newScheduler is a convenience helper that builds the scheduler from cwd.
func newScheduler() (*schedule.Scheduler, error) {
	wd, _ := os.Getwd()
	s, err := schedule.NewScheduler(wd, schedStatePath())
	if err != nil {
		return nil, fmt.Errorf("load schedule: %w", err)
	}
	return s, nil
}

// runScheduleTUI opens the interactive TUI dashboard (default action).
func runScheduleTUI(c *cli.Context) error {
	sched, err := newScheduler()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return schedule.NewTUI(sched).Run(ctx)
}

// runScheduleEntry runs a single flow by name and exits.
func runScheduleEntry(c *cli.Context) error {
	name := strings.TrimSpace(c.Args().First())
	if name == "" {
		return fmt.Errorf("usage: choreo schedule run <name>")
	}

	sched, err := newScheduler()
	if err != nil {
		return err
	}

	for _, e := range sched.Entries() {
		if strings.EqualFold(e.Name, name) || e.FlowPath == name {
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			fmt.Printf("\n  Running: %s\n\n", e.Name)
			passed := sched.RunEntry(ctx, e)
			if !passed {
				os.Exit(1)
			}
			return nil
		}
	}
	return fmt.Errorf("no schedule entry named %q — run 'choreo schedule list' to see all flows", name)
}

// runScheduleList prints all flows and exits.
func runScheduleList(c *cli.Context) error {
	sched, err := newScheduler()
	if err != nil {
		return err
	}

	entries := sched.Entries()
	if len(entries) == 0 {
		fmt.Println("  No flows found.")
		return nil
	}

	fmt.Printf("\n  %d flows\n\n", len(entries))
	fmt.Printf("  %-28s  %-34s  %-8s  %s\n", "Name", "Flow", "Every", "Status")
	fmt.Println("  " + strings.Repeat("─", 82))

	for _, e := range entries {
		state := sched.State(e.Name)
		interval := "—"
		if e.Interval > 0 {
			interval = schedule.FormatInterval(e.Interval)
		}
		status := "—"
		switch state.Status {
		case schedule.StatusPass:
			status = "✓ pass"
		case schedule.StatusFail:
			status = "✗ fail"
		case schedule.StatusRunning:
			status = "⏳ running"
		}
		fmt.Printf("  %-28s  %-34s  %-8s  %s\n", e.Name, e.FlowPath, interval, status)
	}
	fmt.Println()
	return nil
}

// runScheduleDaemon runs the scheduler headlessly (no TUI).
func runScheduleDaemon(c *cli.Context) error {
	sched, err := newScheduler()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return sched.RunDaemon(ctx)
}
