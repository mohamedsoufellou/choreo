package schedule_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/mohamedsoufellou/choreo/internal/schedule"
)

func TestParseInterval(t *testing.T) {
	t.Parallel()
	entry := schedule.Entry{Every: "@hourly"}
	d, err := entry.Interval()
	if err != nil {
		t.Fatalf("Interval: %v", err)
	}
	if d != time.Hour {
		t.Fatalf("got %v, want 1h", d)
	}
}

func TestEntryIsEnabled(t *testing.T) {
	t.Parallel()
	disabled := false
	e := schedule.Entry{Enabled: &disabled}
	if e.IsEnabled() {
		t.Fatal("expected disabled entry")
	}
	defaultEntry := schedule.Entry{}
	if !defaultEntry.IsEnabled() {
		t.Fatal("expected enabled by default")
	}
}

func TestStateStorePersist(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")

	store := schedule.NewStateStore(path)
	store.SetDone("nightly", true, 2*time.Second, time.Time{})

	store2 := schedule.NewStateStore(path)
	st2 := store2.Get("nightly")
	if st2.Status != schedule.StatusPass {
		t.Fatalf("reloaded status = %q, want pass", st2.Status)
	}
}
