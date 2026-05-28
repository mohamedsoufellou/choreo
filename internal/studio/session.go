package studio

import (
	"sync"

	"github.com/mohamedsoufellou/choreo/pkg/core"
)

// Session holds the active driver connection and event subscribers.
type Session struct {
	mu sync.RWMutex

	driver       core.Driver
	cleanup      func()
	platformInfo *core.PlatformInfo
	config       *StudioConfig
	attached     bool

	subscribers map[chan Event]struct{}
}

func newSession(cfg *StudioConfig) *Session {
	return &Session{
		config:      cfg,
		subscribers: make(map[chan Event]struct{}),
	}
}

func (s *Session) subscribe() chan Event {
	ch := make(chan Event, 64)
	s.mu.Lock()
	s.subscribers[ch] = struct{}{}
	s.mu.Unlock()
	return ch
}

func (s *Session) unsubscribe(ch chan Event) {
	s.mu.Lock()
	delete(s.subscribers, ch)
	s.mu.Unlock()
	close(ch)
}

func (s *Session) emit(ev Event) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for ch := range s.subscribers {
		select {
		case ch <- ev:
		default:
		}
	}
}

func (s *Session) setDriver(driver core.Driver, cleanup func(), info *core.PlatformInfo) {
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
	s.cleanup = nil
	s.driver = nil
	s.platformInfo = nil
	s.attached = false
}

func (s *Session) driverSnapshot() (core.Driver, *core.PlatformInfo, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.driver, s.platformInfo, s.attached
}

func (s *Session) configSnapshot() *StudioConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.config
}
