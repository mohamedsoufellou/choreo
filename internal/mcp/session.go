package mcp

import (
	"sync"

	"github.com/mohamedsoufellou/choreo/pkg/core"
)

// Session holds the active device driver for MCP tool calls.
type Session struct {
	mu sync.RWMutex

	driver       core.Driver
	cleanup      func()
	platformInfo *core.PlatformInfo
	attached     bool
}

func newSession() *Session {
	return &Session{}
}

func (s *Session) attach(driver core.Driver, cleanup func(), info *core.PlatformInfo) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cleanup != nil {
		s.cleanup()
	}
	s.driver = driver
	s.cleanup = cleanup
	s.platformInfo = info
	s.attached = driver != nil
}

func (s *Session) detach() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cleanup != nil {
		s.cleanup()
	}
	s.driver = nil
	s.cleanup = nil
	s.platformInfo = nil
	s.attached = false
}

func (s *Session) snapshot() (core.Driver, *core.PlatformInfo, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.driver, s.platformInfo, s.attached && s.driver != nil
}

func (s *Session) requireDriver() (core.Driver, error) {
	driver, _, attached := s.snapshot()
	if !attached || driver == nil {
		return nil, errNotAttached
	}
	return driver, nil
}
