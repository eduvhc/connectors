package keepalive

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/eduvhc/connectors/teams/client"
)

const DefaultInterval = 30 * time.Second

type Stepper interface {
	Step(ctx context.Context, now time.Time) error
}

type Runner struct {
	Step     Stepper
	Policy   *Policy
	Store    *Store
	Events   *Events
	State    *State
	Metrics  *Metrics
	Gauges   *Gauges
	Interval time.Duration
	Now      func() time.Time
}

func (r *Runner) Run(ctx context.Context) error {
	interval := r.Interval
	if interval <= 0 {
		interval = DefaultInterval
	}
	for {
		r.round(ctx)
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		}
	}
}

func (r *Runner) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *Runner) round(ctx context.Context) {
	now := r.now()
	result := ResultOK
	defer func() {
		if recovered := recover(); recovered != nil {
			result = r.fail(fmt.Errorf("unexpected error: %v", recovered), now)
		}
		_ = r.Store.Save(*r.State)
		if r.Gauges != nil {
			r.Gauges.Publish(*r.State, now)
		}
		if ctx.Err() == nil {
			r.Metrics.Tick(result, time.Since(now))
		}
	}()
	if err := r.Step.Step(ctx, now); err != nil {
		if ctx.Err() == nil {
			result = r.fail(err, now)
		}
		return
	}
	if r.State.Auth != nil {
		r.Events.Record(Event{Type: EventAuthRestored, Text: "Teams sign-in restored"}, now)
		r.State.Auth = nil
	}
	r.Policy.Commit(now)
	r.State.Failures = 0
	r.State.LastError = ""
	r.State.LastSuccess = now.Unix()
}

func (r *Runner) fail(err error, now time.Time) string {
	var authErr *client.AuthError
	if errors.As(err, &authErr) {
		if r.State.Auth == nil {
			r.State.Auth = &AuthFailure{At: now.Format(time.RFC3339), Reason: authErr.Reason}
			r.Events.Record(Event{Type: EventAuthExpired, Text: "Teams sign-in expired: " + authErr.Reason, Reason: authErr.Reason}, now)
		}
		return ResultAuthError
	}
	r.State.Failures++
	reason := err.Error()
	if reason != r.State.LastError {
		r.Events.Record(Event{Type: EventTickFailed, Text: "Teams presence round failed: " + reason, Reason: reason}, now)
	}
	r.State.LastError = reason
	return ResultFailure
}
