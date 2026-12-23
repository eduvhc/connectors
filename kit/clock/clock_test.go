package clock_test

import (
	"testing"
	"time"

	"github.com/eduvhc/connectors/kit/clock"
)

func TestZone(t *testing.T) {
	t.Setenv("TZ", "")
	location, err := clock.Zone("", "Not/AZone", "Europe/Lisbon")
	if err != nil || location.String() != "Europe/Lisbon" {
		t.Fatalf("Zone = %v %v", location, err)
	}
	if _, err := clock.Zone("Mars/Base"); err == nil {
		t.Fatal("bad zone accepted")
	}
	t.Setenv("TZ", ":America/New_York")
	if location, _ := clock.Zone("", "Europe/Lisbon"); location.String() != "America/New_York" {
		t.Fatalf("TZ ignored: %v", location)
	}
	t.Setenv("TZ", "")
	if location, _ := clock.Zone(""); location != time.UTC {
		t.Fatalf("default = %v", location)
	}
}

func TestDayAndLocal(t *testing.T) {
	lisbon, _ := time.LoadLocation("Europe/Lisbon")
	now := time.Date(2026, 7, 1, 23, 30, 0, 0, time.UTC)
	for value, want := range map[string]string{"": "2026-07-02", "tomorrow": "2026-07-03", "yesterday": "2026-07-01", "2026-12-30": "2026-12-30"} {
		got, err := clock.Day(value, lisbon, now)
		if err != nil || got.Format("2006-01-02") != want || got.Location() != lisbon {
			t.Fatalf("Day(%q) = %v %v, want %s", value, got, err, want)
		}
	}
	if _, err := clock.Day("soon", lisbon, now); err == nil {
		t.Fatal("bad day accepted")
	}
	if got := clock.Local("2026-07-01T09:00:00Z", lisbon, "2006-01-02 15:04"); got != "2026-07-01 10:00" {
		t.Fatalf("Local = %q", got)
	}
	if got := clock.Local("not a time", lisbon, time.RFC3339); got != "not a time" {
		t.Fatalf("Local passthrough = %q", got)
	}
}
