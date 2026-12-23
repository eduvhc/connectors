package keepalive

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/eduvhc/connectors/teams/client"
)

var lisbon = time.FixedZone("WEST", 3600)

func at(day string, hour, minute int) time.Time {
	parsed, _ := time.Parse(dateLayout, day)
	return time.Date(parsed.Year(), parsed.Month(), parsed.Day(), hour, minute, 0, 0, lisbon)
}

func testSchedule(t *testing.T, slack string) Schedule {
	t.Helper()
	env := map[string]string{"KEEP_ACTIVE_FROM": "0900", "KEEP_ACTIVE_UNTIL": "1800", "KEEP_ACTIVE_SLACK": slack}
	schedule, err := ScheduleFromEnv(func(key string) string { return env[key] })
	if err != nil {
		t.Fatal(err)
	}
	return schedule
}

func available() client.PresenceStatus {
	return client.PresenceStatus{Availability: "Available", Activity: "Available"}
}

func newPolicy(t *testing.T, state *State) *Policy {
	t.Helper()
	dir := t.TempDir()
	return &Policy{
		Schedule: testSchedule(t, "0"),
		State:    state,
		Events:   NewEvents(filepath.Join(dir, eventsFile), slog.New(slog.NewJSONHandler(io.Discard, nil))),
	}
}

type fakeStep struct {
	errs []error
	n    int
}

func (f *fakeStep) Step(context.Context, time.Time) error {
	err := f.errs[min(f.n, len(f.errs)-1)]
	f.n++
	return err
}

func newRunner(t *testing.T, step Stepper, clock *time.Time) (*Runner, *State) {
	t.Helper()
	store := NewStore(t.TempDir())
	state := store.Load()
	events := NewEvents(store.EventsPath(), slog.New(slog.NewJSONHandler(io.Discard, nil)))
	return &Runner{
		Step:   step,
		Policy: &Policy{Schedule: testSchedule(t, "0"), State: &state, Events: events},
		Store:  store, Events: events, State: &state,
		Now: func() time.Time { return *clock },
	}, &state
}
