package keepalive

import (
	"context"
	"testing"
	"time"

	_ "time/tzdata"
)

func everyDay(t *testing.T) Schedule {
	t.Helper()
	schedule := testSchedule(t, "0")
	schedule.Days = map[int]bool{1: true, 2: true, 3: true, 4: true, 5: true, 6: true, 7: true}
	return schedule
}

func TestScheduleFollowsTheWallClockOnDSTChangeDays(t *testing.T) {
	zone, err := time.LoadLocation("Europe/Lisbon")
	if err != nil {
		t.Fatal(err)
	}
	for _, day := range []string{"2026-03-29", "2026-10-25"} {
		parsed, _ := time.Parse(dateLayout, day)
		at := func(hour, minute int) time.Time {
			return time.Date(parsed.Year(), parsed.Month(), parsed.Day(), hour, minute, 0, 0, zone)
		}
		schedule := everyDay(t)
		if !schedule.Inside(at(9, 0)) || !schedule.Inside(at(17, 59)) || schedule.Inside(at(18, 0)) || schedule.Inside(at(8, 59)) {
			t.Errorf("%s: window must be 09:00 to 18:00 on the wall clock", day)
		}
		late, when, ok := schedule.SinceEnd(at(18, 45))
		if !ok || late != 45 || when == "" {
			t.Errorf("%s: SinceEnd = %d %q %v", day, late, when, ok)
		}
		next := time.Date(parsed.Year(), parsed.Month(), parsed.Day()+1, 8, 0, 0, 0, zone)
		if late, _, ok := schedule.SinceEnd(next); !ok || late != int(next.Sub(at(18, 0)).Minutes()) {
			t.Errorf("%s: overnight lateness %d", day, late)
		}
	}
}

func TestPolicySwitchesAtTheWallClockOnDSTChangeDays(t *testing.T) {
	zone, _ := time.LoadLocation("Europe/Lisbon")
	for _, day := range []string{"2026-03-29", "2026-10-25"} {
		parsed, _ := time.Parse(dateLayout, day)
		policy := newPolicy(t, &State{})
		policy.Schedule = everyDay(t)
		in := time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 9, 30, 0, 0, zone)
		out := time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 18, 30, 0, 0, zone)
		if action, _ := policy.Decide(context.Background(), available(), in); action.Heartbeat == nil || action.Heartbeat.Availability != "Available" {
			t.Errorf("%s in hours: %+v", day, action)
		}
		if action, _ := policy.Decide(context.Background(), available(), out); action.Heartbeat == nil || action.Heartbeat.Availability != "Away" {
			t.Errorf("%s after hours: %+v", day, action)
		}
	}
}
