package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/keepalive"
)

type onceStepper struct {
	cancel context.CancelFunc
	policy client.PresencePolicy
	calls  int
}

func (s *onceStepper) Step(ctx context.Context, now time.Time) error {
	s.calls++
	_, err := s.policy.Decide(ctx, client.PresenceStatus{Availability: "Available", Activity: "Available"}, now)
	s.cancel()
	return err
}

func TestPresenceRunHealthAndEvents(t *testing.T) {
	t.Setenv("TMS_DATA_DIR", t.TempDir())
	t.Setenv("KEEP_ACTIVE_DAYS", "1 2 3 4 5 6 7")
	t.Setenv("KEEP_ACTIVE_FROM", "0000")
	t.Setenv("KEEP_ACTIVE_UNTIL", "2359")
	var out, errBuf bytes.Buffer
	app := NewApp("test", &out, &errBuf)
	ctx, cancel := context.WithCancel(context.Background())
	stepper := &onceStepper{cancel: cancel}
	app.controller = func(_ client.Config, endpointID string, policy client.PresencePolicy) keepalive.Stepper {
		if endpointID == "" {
			t.Error("the endpoint id must be stable and non-empty")
		}
		stepper.policy = policy
		return stepper
	}
	if code := app.Run(ctx, []string{"presence", "run", "--interval", "1h"}); code != 0 {
		t.Fatalf("run: code=%d err=%q", code, errBuf.String())
	}
	if stepper.calls != 1 {
		t.Fatalf("calls = %d", stepper.calls)
	}
	out.Reset()
	if code := app.Run(context.Background(), []string{"presence", "health"}); code != 0 || !strings.Contains(out.String(), "Teams shows you online") {
		t.Fatalf("health: code=%d out=%q", code, out.String())
	}
	out.Reset()
	if code := app.Run(context.Background(), []string{"presence", "events", "5"}); code != 0 || !strings.Contains(out.String(), keepalive.EventPresenceChanged) {
		t.Fatalf("events: code=%d out=%q", code, out.String())
	}
}

func TestPresenceRunRejectsBadSchedule(t *testing.T) {
	t.Setenv("TMS_DATA_DIR", t.TempDir())
	t.Setenv("KEEP_ACTIVE_FROM", "nine")
	var errBuf bytes.Buffer
	app := NewApp("test", nil, &errBuf)
	if code := app.Run(context.Background(), []string{"presence", "run"}); code != 2 || !strings.Contains(errBuf.String(), "KEEP_ACTIVE_FROM") {
		t.Fatalf("code=%d err=%q", code, errBuf.String())
	}
}

func TestPresenceHealthFailsBeforeAnyRound(t *testing.T) {
	t.Setenv("TMS_DATA_DIR", t.TempDir())
	var out bytes.Buffer
	if code := NewApp("test", &out, nil).Run(context.Background(), []string{"presence", "health"}); code != 1 || !strings.Contains(out.String(), "has not completed") {
		t.Fatalf("code=%d out=%q", code, out.String())
	}
}
