package keepalive

import (
	"testing"
	"time"
)

func TestBackoffDelayGrowsCapsAndJitters(t *testing.T) {
	interval := 30 * time.Second
	if got := backoffDelay(interval, ResultOK, 0, 0.5); got != interval {
		t.Fatalf("ok: %v", got)
	}
	if got := backoffDelay(interval, ResultFailure, 2, 0.5); got != interval {
		t.Fatalf("below the threshold: %v", got)
	}
	if got := backoffDelay(interval, ResultFailure, 3, 0.5); got != 2*interval {
		t.Fatalf("first backoff: %v", got)
	}
	if got := backoffDelay(interval, ResultAuthError, 1, 0.5); got != 2*interval {
		t.Fatalf("auth backs off at once: %v", got)
	}
	if got := backoffDelay(interval, ResultFailure, 50, 0.5); got != maxBackoff {
		t.Fatalf("cap: %v", got)
	}
	low, high := backoffDelay(interval, ResultFailure, 4, 0), backoffDelay(interval, ResultFailure, 4, 1)
	if low >= high || low < 4*interval*8/10 || high > 4*interval*12/10 {
		t.Fatalf("jitter %v %v", low, high)
	}
	if got := backoffDelay(10*time.Minute, ResultFailure, 9, 0.5); got != 10*time.Minute {
		t.Fatalf("an interval above the cap is kept: %v", got)
	}
}
