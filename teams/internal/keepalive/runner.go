package keepalive

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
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
	Jitter   func() float64

	streak   int
	saveFail string
}

func (r *Runner) Run(ctx context.Context) error {
	interval := r.Interval
	if interval <= 0 {
		interval = DefaultInterval
	}
	for {
		result := r.round(ctx)
		if result == ResultOK {
			r.streak = 0
		} else {
			r.streak++
		}
		timer := time.NewTimer(backoffDelay(interval, result, r.streak, r.jitter()))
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

func (r *Runner) jitter() float64 {
	if r.Jitter != nil {
		return r.Jitter()
	}
	return rand.Float64()
}

func (r *Runner) round(ctx context.Context) (result string) {
	now := r.now()
	started := time.Now()
	result = ResultOK
	defer func() {
		if recovered := recover(); recovered != nil {
			result = r.fail(fmt.Errorf("unexpected error: %v", recovered), now)
		}
		r.save(now)
		if r.Gauges != nil {
			r.Gauges.Publish(*r.State, now)
		}
		if ctx.Err() == nil {
			r.Metrics.Tick(result, time.Since(started))
		}
	}()
	if err := r.Step.Step(ctx, now); err != nil {
		if ctx.Err() == nil {
			result = r.fail(err, now)
		}
		return result
	}
	if r.State.Auth != nil {
		r.Events.Record(Event{Type: EventAuthRestored, Text: "Teams sign-in restored"}, now)
		r.State.Auth = nil
	}
	r.Policy.Commit(now)
	r.State.Failures = 0
	r.State.LastError = ""
	r.State.LastSuccess = now.Unix()
	return result
}

func (r *Runner) save(now time.Time) {
	err := r.Store.Save(*r.State)
	switch {
	case err == nil:
		r.saveFail = ""
	case err.Error() != r.saveFail:
		r.saveFail = err.Error()
		r.Events.Record(Event{Type: EventStateSaveFailed, Text: "Teams presence state was not saved: " + r.saveFail, Reason: r.saveFail}, now)
	}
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
