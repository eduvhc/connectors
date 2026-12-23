package keepalive

import (
	"testing"
)

func TestScheduleFromEnvRejectsBadValues(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"clock":      {"KEEP_ACTIVE_FROM": "9am"},
		"order":      {"KEEP_ACTIVE_FROM": "1800", "KEEP_ACTIVE_UNTIL": "0900"},
		"day":        {"KEEP_ACTIVE_DAYS": "1 8"},
		"slack":      {"KEEP_ACTIVE_SLACK": "-1"},
		"number":     {"KEEP_ACTIVE_SLACK": "x"},
		"big slack":  {"KEEP_ACTIVE_SLACK": "500"},
		"short":      {"KEEP_ACTIVE_FROM": "0900", "KEEP_ACTIVE_UNTIL": "0930"},
		"edge slack": {"KEEP_ACTIVE_FROM": "0020", "KEEP_ACTIVE_SLACK": "30"},
	} {
		if _, err := ScheduleFromEnv(func(key string) string { return env[key] }); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestScheduleWindowAndDays(t *testing.T) {
	schedule := testSchedule(t, "0")
	if !schedule.Inside(at("2026-12-23", 9, 0)) || schedule.Inside(at("2026-12-23", 18, 0)) {
		t.Fatal("window is [09:00, 18:00)")
	}
	if schedule.Inside(at("2026-12-26", 12, 0)) {
		t.Fatal("Saturday is not a working day")
	}
	late, when, ok := schedule.SinceEnd(at("2026-12-23", 18, 45))
	if !ok || late != 45 || when != "Wed 18:00" {
		t.Fatalf("SinceEnd = %d %q %v", late, when, ok)
	}
	late, when, ok = schedule.SinceEnd(at("2026-12-26", 10, 0))
	if !ok || when != "Fri 18:00" || late != 16*60 {
		t.Fatalf("weekend SinceEnd = %d %q %v", late, when, ok)
	}
}

func TestScheduleSlackIsStablePerDay(t *testing.T) {
	schedule := testSchedule(t, "10")
	first := schedule.Hours(at("2026-12-23", 8, 0))
	if first != schedule.Hours(at("2026-12-23", 20, 0)) {
		t.Fatal("slack must not change within a day")
	}
	start, end := schedule.window(at("2026-12-23", 8, 0))
	if start < 530 || start > 540 || end < 1080 || end > 1090 {
		t.Fatalf("window %d-%d outside slack", start, end)
	}
}
