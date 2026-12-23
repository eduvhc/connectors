package keepalive

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/eduvhc/connectors/teams/client"
)

func TestRunnerCountsFailuresAndRecovers(t *testing.T) {
	now := at("2026-12-23", 10, 0)
	runner, state := newRunner(t, &fakeStep{errs: []error{errors.New("HTTP 500"), errors.New("HTTP 500"), nil}}, &now)
	runner.round(context.Background())
	runner.round(context.Background())
	if state.Failures != 2 || state.LastError != "HTTP 500" {
		t.Fatalf("after failures: %+v", state)
	}
	if lines := Tail(runner.Store.EventsPath(), 0); len(lines) != 1 {
		t.Fatalf("the same failure must be logged once, got %v", lines)
	}
	runner.round(context.Background())
	if state.Failures != 0 || state.LastError != "" || state.LastSuccess != now.Unix() {
		t.Fatalf("after recovery: %+v", state)
	}
	if saved := runner.Store.Load(); saved.LastSuccess != now.Unix() {
		t.Fatal("state was not persisted")
	}
}

func TestRunnerRecordsAuthExpiryOnceAndRestore(t *testing.T) {
	now := at("2026-12-23", 10, 0)
	expired := &client.AuthError{Reason: "refresh token revoked"}
	runner, state := newRunner(t, &fakeStep{errs: []error{expired, expired, nil}}, &now)
	runner.round(context.Background())
	runner.round(context.Background())
	if state.Auth == nil || state.Failures != 0 {
		t.Fatalf("auth failure: %+v", state)
	}
	runner.round(context.Background())
	lines := strings.Join(Tail(runner.Store.EventsPath(), 0), "\n")
	if strings.Count(lines, EventAuthExpired) != 1 || !strings.Contains(lines, EventAuthRestored) || state.Auth != nil {
		t.Fatalf("events: %s", lines)
	}
}

func TestRunnerKeepsPersistentEndpointID(t *testing.T) {
	store := NewStore(t.TempDir())
	first := store.Load()
	if len(first.EndpointID) != 36 {
		t.Fatalf("endpoint id %q", first.EndpointID)
	}
	if err := store.Save(first); err != nil {
		t.Fatal(err)
	}
	if store.Load().EndpointID != first.EndpointID {
		t.Fatal("endpoint id must survive a restart")
	}
}

func TestRunStopsOnCancel(t *testing.T) {
	now := at("2026-12-23", 10, 0)
	runner, _ := newRunner(t, &fakeStep{errs: []error{nil}}, &now)
	runner.Interval = time.Hour
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)
	go func() { done <- runner.Run(ctx) }()
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
