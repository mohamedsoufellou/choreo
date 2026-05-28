package schedule

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ScheduleEntry is the combined runtime representation of one flow entry.
// Scheduled entries (from schedule.yaml) have Interval > 0.
// Auto-detected entries (found by directory walk) have IsDetected = true.
type ScheduleEntry struct {
	Name       string
	FlowPath   string        // relative or absolute path to the flow yaml
	Interval   time.Duration // 0 = manual-only
	Platform   string
	Device     string
	Env        map[string]string
	IsDetected bool // true = auto-discovered, not in schedule.yaml
}

// Scheduler manages and executes scheduled flows.
type Scheduler struct {
	mu         sync.Mutex
	entries    []ScheduleEntry
	store      *StateStore
	choreoPath string
	rootDir    string
}

// NewScheduler builds a Scheduler from schedule.yaml in rootDir (if present)
// plus all .yaml/.yml files auto-detected in rootDir.
// statePath is where run state is persisted across restarts.
func NewScheduler(rootDir, statePath string) (*Scheduler, error) {
	choreoPath, err := os.Executable()
	if err != nil {
		choreoPath = "choreo"
	}

	cfgPath := filepath.Join(rootDir, "schedule.yaml")
	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		return nil, err
	}

	store := NewStateStore(statePath)

	s := &Scheduler{
		choreoPath: choreoPath,
		rootDir:    rootDir,
		store:      store,
	}

	// Add configured entries first.
	scheduled := map[string]bool{} // track by absolute flow path
	for _, e := range cfg.Schedules {
		if !e.IsEnabled() {
			continue
		}
		interval, err := e.Interval()
		if err != nil {
			fmt.Fprintf(os.Stderr, "  schedule %q: %v\n", e.Name, err)
			continue
		}
		flowPath := e.Flow
		if !filepath.IsAbs(flowPath) {
			flowPath = filepath.Join(rootDir, flowPath)
		}
		absFlow, _ := filepath.Abs(flowPath)

		name := e.Name
		if name == "" {
			name = strings.TrimSuffix(filepath.Base(e.Flow), filepath.Ext(e.Flow))
		}

		s.entries = append(s.entries, ScheduleEntry{
			Name:     name,
			FlowPath: e.Flow, // keep original relative path for display
			Interval: interval,
			Platform: e.Platform,
			Device:   e.Device,
			Env:      e.Env,
		})
		scheduled[absFlow] = true

		// Initialise NextRun if this entry has a schedule and hasn't run yet.
		if interval > 0 {
			state := store.Get(name)
			if state.NextRun.IsZero() {
				next := time.Now()
				if !state.LastRun.IsZero() {
					next = state.LastRun.Add(interval)
				}
				store.SetNextRun(name, next)
			}
		}
	}

	// Auto-detect remaining YAML flows in the directory.
	detected, _ := detectFlows(rootDir)
	for _, absPath := range detected {
		if scheduled[absPath] {
			continue
		}
		rel, _ := filepath.Rel(rootDir, absPath)
		if rel == "" {
			rel = absPath
		}
		name := strings.TrimSuffix(filepath.Base(absPath), filepath.Ext(absPath))
		s.entries = append(s.entries, ScheduleEntry{
			Name:       name,
			FlowPath:   filepath.ToSlash(rel),
			IsDetected: true,
		})
	}

	return s, nil
}

// Entries returns a snapshot of all entries.
func (s *Scheduler) Entries() []ScheduleEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := make([]ScheduleEntry, len(s.entries))
	copy(cp, s.entries)
	return cp
}

// State returns the current run state for the named entry.
func (s *Scheduler) State(name string) *EntryState {
	return s.store.Get(name)
}

// RunEntry executes a single entry's flow synchronously, streaming output to
// the current process's stdout/stderr. Returns true on success.
func (s *Scheduler) RunEntry(ctx context.Context, entry ScheduleEntry) bool {
	s.store.SetRunning(entry.Name)
	start := time.Now()

	args := []string{"test", entry.FlowPath}
	if entry.Platform != "" {
		args = append(args, "--platform", entry.Platform)
	}
	if entry.Device != "" {
		args = append(args, "--device", entry.Device)
	}
	for k, v := range entry.Env {
		args = append(args, "-e", k+"="+v)
	}

	cmd := exec.CommandContext(ctx, s.choreoPath, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Dir = s.rootDir

	err := cmd.Run()
	dur := time.Since(start)
	passed := err == nil

	var next time.Time
	if entry.Interval > 0 {
		next = time.Now().Add(entry.Interval)
	}
	s.store.SetDone(entry.Name, passed, dur, next)
	return passed
}

// RunDaemon starts a headless scheduler loop, firing due entries in the background.
// Blocks until ctx is cancelled.
func (s *Scheduler) RunDaemon(ctx context.Context) error {
	entries := s.Entries()
	fmt.Printf("  choreo schedule daemon — %d flows\n\n", len(entries))
	for _, e := range entries {
		if e.Interval > 0 {
			state := s.store.Get(e.Name)
			fmt.Printf("  • %-30s  every %-6s  next: %s\n",
				e.Name, FormatInterval(e.Interval), FormatNextRun(state.NextRun))
		}
	}
	fmt.Println()

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			s.tick(ctx)
		}
	}
}

// tick fires any scheduled entries that are due. Called periodically.
func (s *Scheduler) tick(ctx context.Context) {
	now := time.Now()
	for _, e := range s.Entries() {
		if e.Interval == 0 {
			continue
		}
		state := s.store.Get(e.Name)
		if state.Status == StatusRunning {
			continue
		}
		if state.NextRun.IsZero() || now.After(state.NextRun) {
			fmt.Printf("  ⏰ %s\n", e.Name)
			go func(entry ScheduleEntry) {
				s.RunEntry(ctx, entry)
			}(e)
		}
	}
}

// skipDirs mirrors the Studio flow walker's skip list.
var skipDirs = map[string]bool{
	".git": true, ".github": true, ".choreo": true,
	"node_modules": true, "pkg": true, "web": true,
	"reports": true, "cache": true, "drivers": true,
	"dist": true, "build": true, "vendor": true,
	"packaging": true, "testdata": true,
}

// detectFlows returns absolute paths to all .yaml/.yml files in rootDir,
// excluding schedule.yaml itself and paths inside skipDirs.
func detectFlows(rootDir string) ([]string, error) {
	var paths []string
	err := filepath.WalkDir(rootDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path == rootDir {
				return nil
			}
			name := filepath.Base(path)
			if skipDirs[name] || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".yaml" && ext != ".yml" {
			return nil
		}
		if filepath.Base(path) == "schedule.yaml" {
			return nil
		}
		abs, _ := filepath.Abs(path)
		paths = append(paths, abs)
		return nil
	})
	return paths, err
}
