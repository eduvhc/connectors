package keepalive

import (
	"strings"
	"testing"
	"time"
)

func TestHealth(t *testing.T) {
	schedule := testSchedule(t, "0")
	now := at("2026-12-23", 10, 0)
	good := State{LastSuccess: now.Add(-time.Minute).Unix(), Category: CategoryOnline, Availability: "Available"}
	if message, ok := Health(good, schedule, now); !ok || message != "Teams shows you online" {
		t.Fatalf("good: %q %v", message, ok)
	}
	for name, test := range map[string]struct {
		state State
		now   time.Time
		want  string
	}{
		"auth":     {State{Auth: &AuthFailure{Reason: "revoked"}}, now, "signed out"},
		"failures": {State{Failures: 3, LastError: "HTTP 500", LastSuccess: now.Unix()}, now, "3 times"},
		"never":    {State{}, now, "since never"},
		"stale":    {State{LastSuccess: now.Add(-7 * time.Minute).Unix()}, now, "has not completed"},
		"stuck":    {State{LastSuccess: now.Unix(), AppearAway: "09:00"}, now, "still active"},
		"late":     {State{LastSuccess: at("2026-12-23", 19, 0).Unix(), Availability: "Available", Activity: "Available"}, at("2026-12-23", 19, 0), "after the working hours ended"},
	} {
		message, ok := Health(test.state, schedule, test.now)
		if ok || !strings.Contains(message, test.want) {
			t.Errorf("%s: %q %v", name, message, ok)
		}
	}
	if message, ok := Health(State{LastSuccess: now.Unix(), OutOfOffice: true}, schedule, now); !ok || !strings.Contains(message, "Out of office") {
		t.Errorf("out of office: %q %v", message, ok)
	}
}
