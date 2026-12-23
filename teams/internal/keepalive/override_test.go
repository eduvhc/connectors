package keepalive

import (
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func intp(value int) *int { return &value }

func TestApplyChangesOnlyWhatIsGiven(t *testing.T) {
	now := at("2026-12-23", 10, 0)
	current := testSchedule(t, "10")
	next, through, err := apply(current, "", Request{From: "08:30", Until: "1800", SlackMinutes: intp(15)}, now)
	if err != nil || through != "" {
		t.Fatalf("Apply = %v %q", err, through)
	}
	if info := next.Info(); info.From != "08:30" || info.Until != "18:00" || info.SlackMinutes != 15 || len(info.Days) != 5 {
		t.Fatalf("info = %+v", info)
	}
	kept, _, err := apply(current, "", Request{From: "0830"}, now)
	if err != nil || kept.Until != current.Until || kept.Slack != 10 {
		t.Fatalf("omitted fields must stay: %+v %v", kept.Info(), err)
	}
	none, _, err := apply(current, "", Request{SlackMinutes: intp(0)}, now)
	if err != nil || none.Slack != 0 {
		t.Fatalf("an explicit zero removes the randomness: %+v %v", none.Info(), err)
	}
}

func TestApplyRejectsWhatCouldKeepYouOnlineAllNight(t *testing.T) {
	now := at("2026-12-23", 10, 0)
	current := testSchedule(t, "0")
	for name, request := range map[string]Request{
		"bad clock":       {From: "9am"},
		"reversed":        {From: "1800", Until: "0900"},
		"too short":       {From: "0900", Until: "0930"},
		"too much slack":  {SlackMinutes: intp(61)},
		"negative slack":  {SlackMinutes: intp(-1)},
		"before midnight": {From: "0020", SlackMinutes: intp(30)},
		"after midnight":  {Until: "2345", SlackMinutes: intp(30)},
		"bad day":         {Days: "mon-funday"},
		"past through":    {Through: "2026-12-22"},
		"far through":     {Through: "2027-06-01"},
		"bad through":     {Through: "tomorrow"},
	} {
		if _, _, err := apply(current, "", request, now); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestParseDays(t *testing.T) {
	for input, want := range map[string][]int{
		"mon-fri":          {1, 2, 3, 4, 5},
		"Mon, Wed fri":     {1, 3, 5},
		"1 3 5":            {1, 3, 5},
		"sat-mon":          {1, 6, 7},
		"sunday":           {7},
		"tuesday-thursday": {2, 3, 4},
	} {
		days, err := ParseDays(input)
		if err != nil {
			t.Errorf("%q: %v", input, err)
			continue
		}
		if got := (Schedule{Days: days}).Info().Days; !slices.Equal(got, want) {
			t.Errorf("%q = %v, want %v", input, got, want)
		}
	}
	if _, err := ParseDays("  "); err == nil {
		t.Error("an empty list must fail")
	}
}

func TestRequestDescribesTheLimitsItEnforces(t *testing.T) {
	field := func(name string) string {
		f, _ := reflect.TypeOf(Request{}).FieldByName(name)
		return f.Tag.Get("jsonschema")
	}
	for name, limit := range map[string]int{"Until": minWindowMinutes, "SlackMinutes": maxSlackMinutes, "Through": maxThroughDays} {
		if !strings.Contains(field(name), strconv.Itoa(limit)) {
			t.Errorf("%s does not mention %d: %q", name, limit, field(name))
		}
	}
}

func TestApplyKeepsAnEarlierThroughUnlessCleared(t *testing.T) {
	now := at("2026-12-23", 10, 0)
	current := testSchedule(t, "0")
	through, err := resolveThrough(Request{From: "0830"}, "2026-12-30", now)
	if err != nil || through != "2026-12-30" {
		t.Fatalf("omitted through must carry over: %q %v", through, err)
	}
	through, err = resolveThrough(Request{Through: "2026-12-25"}, "2026-12-30", now)
	if err != nil || through != "2026-12-25" {
		t.Fatalf("a given through replaces: %q %v", through, err)
	}
	through, err = resolveThrough(Request{Through: "none"}, "2026-12-30", now)
	if err != nil || through != "" {
		t.Fatalf("none clears: %q %v", through, err)
	}
	if _, _, err := apply(current, "", Request{Through: "none"}, now); err != nil {
		t.Fatal(err)
	}
}
