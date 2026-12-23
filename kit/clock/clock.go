package clock

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// Zone returns the location for a request. A non-empty requested name must be a
// valid IANA zone or Zone fails. Otherwise it tries the TZ variable and then
// each fallback in order, skipping empty, "Local" and unknown names without
// error, and ends at UTC, so a bad TZ never fails a call.
func Zone(requested string, fallbacks ...string) (*time.Location, error) {
	if requested = strings.TrimSpace(requested); requested != "" {
		location, err := time.LoadLocation(requested)
		if err != nil {
			return nil, fmt.Errorf("timezone must be an IANA time zone, got %q", requested)
		}
		return location, nil
	}
	candidates := append([]string{strings.TrimPrefix(os.Getenv("TZ"), ":")}, fallbacks...)
	for _, candidate := range candidates {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" || candidate == "Local" {
			continue
		}
		if location, err := time.LoadLocation(candidate); err == nil {
			return location, nil
		}
	}
	return time.UTC, nil
}

func Day(value string, location *time.Location, now time.Time) (time.Time, error) {
	now = now.In(location)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location)
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "today":
		return today, nil
	case "tomorrow":
		return today.AddDate(0, 0, 1), nil
	case "yesterday":
		return today.AddDate(0, 0, -1), nil
	}
	parsed, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(value), location)
	if err != nil {
		return time.Time{}, fmt.Errorf("day must be today, tomorrow, yesterday or YYYY-MM-DD, got %q", value)
	}
	return parsed, nil
}

func Local(value string, location *time.Location, layout string) string {
	if value == "" || location == nil {
		return value
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return value
	}
	return parsed.In(location).Format(layout)
}
