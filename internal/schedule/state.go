package schedule

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Status values for EntryState.
const (
	StatusNever   = ""
	StatusRunning = "running"
	StatusPass    = "pass"
	StatusFail    = "fail"
)

// EntryState tracks runtime state for a single scheduled entry.
type EntryState struct {
	LastRun  time.Time     `json:"lastRun,omitempty"`
	NextRun  time.Time     `json:"nextRun,omitempty"`
	Status   string        `json:"status"`
	Duration time.Duration `json:"duration,omitempty"`
}

// StateStore persists and serves runtime state for all entries.
// Backed by a JSON file; safe for concurrent access.
type StateStore struct {
	mu     sync.RWMutex
	states map[string]*EntryState
	path   string
}

// NewStateStore creates a state store backed by the given JSON file path.
// Existing state is loaded on construction; missing file is silently ignored.
func NewStateStore(path string) *StateStore {
	s := &StateStore{
		states: make(map[string]*EntryState),
		path:   path,
	}
	_ = s.load()
	return s
}

// Get returns a copy of the state for the named entry. Never returns nil.
func (s *StateStore) Get(name string) *EntryState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if st, ok := s.states[name]; ok {
		cp := *st
		return &cp
	}
	return &EntryState{Status: StatusNever}
}

// SetRunning marks an entry as currently executing.
func (s *StateStore) SetRunning(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.getOrCreate(name)
	st.Status = StatusRunning
}

// SetDone records the result after a run completes.
// next is the time of the next scheduled run (zero if manual-only).
func (s *StateStore) SetDone(name string, passed bool, dur time.Duration, next time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.getOrCreate(name)
	st.LastRun = time.Now()
	st.Duration = dur
	st.NextRun = next
	if passed {
		st.Status = StatusPass
	} else {
		st.Status = StatusFail
	}
	_ = s.save()
}

// SetNextRun updates just the next scheduled run time (used at startup).
func (s *StateStore) SetNextRun(name string, next time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.getOrCreate(name)
	st.NextRun = next
	_ = s.save()
}

// getOrCreate returns the state for name, creating it if needed. Caller must hold mu.
func (s *StateStore) getOrCreate(name string) *EntryState {
	if st, ok := s.states[name]; ok {
		return st
	}
	st := &EntryState{Status: StatusNever}
	s.states[name] = st
	return st
}

// -- persistence --

type stateFile struct {
	States map[string]*EntryState `json:"states"`
}

func (s *StateStore) load() error {
	data, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var f stateFile
	if err := json.Unmarshal(data, &f); err != nil {
		return err
	}
	if f.States != nil {
		s.states = f.States
	}
	return nil
}

func (s *StateStore) save() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	f := stateFile{States: s.states}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, data, 0o644)
}
