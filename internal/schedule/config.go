// Package schedule provides flow scheduling, state management, and an interactive TUI dashboard.
package schedule

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

// Config holds all scheduled flow entries read from schedule.yaml.
type Config struct {
	Schedules []Entry `yaml:"schedules"`
}

// Entry defines one scheduled flow.
type Entry struct {
	Name     string            `yaml:"name"`
	Flow     string            `yaml:"flow"`
	Every    string            `yaml:"every"`    // "1h", "30m", "@daily", "@hourly", "@weekly"
	Platform string            `yaml:"platform"` // ios, android, web
	Device   string            `yaml:"device"`   // device ID or name
	Env      map[string]string `yaml:"env"`
	Enabled  *bool             `yaml:"enabled"` // nil = true
}

// IsEnabled returns true unless the entry was explicitly disabled.
func (e *Entry) IsEnabled() bool {
	return e.Enabled == nil || *e.Enabled
}

// Interval parses the Every field into a duration.
// Returns 0 (no error) when Every is empty — meaning manual-only.
func (e *Entry) Interval() (time.Duration, error) {
	return parseInterval(e.Every)
}

// parseInterval converts a human-readable interval string to time.Duration.
// Supported: "1h", "30m", "6h", "@hourly", "@daily", "@weekly", "@monthly", "" (manual).
func parseInterval(s string) (time.Duration, error) {
	switch s {
	case "", "manual":
		return 0, nil
	case "@hourly":
		return time.Hour, nil
	case "@daily":
		return 24 * time.Hour, nil
	case "@weekly":
		return 7 * 24 * time.Hour, nil
	case "@monthly":
		return 30 * 24 * time.Hour, nil
	default:
		d, err := time.ParseDuration(s)
		if err != nil {
			return 0, fmt.Errorf("invalid interval %q: use e.g. 1h, 30m, @daily, @hourly", s)
		}
		return d, nil
	}
}

// LoadConfig reads a schedule.yaml file.
// Returns an empty Config (no error) when the file does not exist.
func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return &Config{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read schedule config: %w", err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse schedule config: %w", err)
	}
	return &cfg, nil
}

// FormatInterval renders a duration as a short human string (e.g. "1h", "30m", "2d").
func FormatInterval(d time.Duration) string {
	if d == 0 {
		return "manual"
	}
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	switch {
	case h >= 24 && h%24 == 0:
		return fmt.Sprintf("%dd", h/24)
	case h > 0 && m == 0:
		return fmt.Sprintf("%dh", h)
	case h > 0:
		return fmt.Sprintf("%dh%dm", h, m)
	default:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
}

// FormatNextRun returns a short string like "in 3m" or "overdue" for a next-run time.
func FormatNextRun(t time.Time) string {
	if t.IsZero() {
		return "now"
	}
	until := time.Until(t)
	if until <= 0 {
		return "overdue"
	}
	return "in " + FormatInterval(until)
}

// FormatAgo returns a short "X ago" duration (e.g. "3m", "2h", "1d").
func FormatAgo(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}
