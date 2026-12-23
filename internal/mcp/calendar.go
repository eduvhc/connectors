package mcp

import (
	"context"
	"strings"
	"time"

	teams "github.com/eduvhc/tms/teams"
	toolkitmcp "github.com/eduvhc/toolkit/mcp"
)

type calendarInput struct {
	From        string `json:"from,omitempty" jsonschema:"today, tomorrow or YYYY-MM-DD"`
	Days        int    `json:"days,omitempty" jsonschema:"number of days, 1 to 14"`
	Timezone    string `json:"timezone,omitempty" jsonschema:"IANA time zone"`
	IncludeBody bool   `json:"include_body,omitempty" jsonschema:"include the event body when true"`
	IncludeLink bool   `json:"include_link,omitempty" jsonschema:"include the join link when true"`
}

type calendarItem struct {
	Subject   string `json:"subject"`
	Start     string `json:"start"`
	End       string `json:"end"`
	Organizer string `json:"organizer,omitempty"`
	JoinURL   string `json:"joinUrl,omitempty"`
	Location  string `json:"location,omitempty"`
	Response  string `json:"response,omitempty"`
	Body      string `json:"body,omitempty"`
}

type calendarOutput struct {
	Events    []calendarItem `json:"events"`
	Truncated bool           `json:"truncated,omitempty"`
	Hint      string         `json:"hint,omitempty"`
}

func (t *toolset) calendar(ctx context.Context, input calendarInput) (calendarOutput, error) {
	cfg := t.config()
	location, err := resolveZone(input.Timezone, cfg)
	if err != nil {
		return calendarOutput{}, err
	}
	now := configNow(cfg).In(location)
	var from time.Time
	switch strings.ToLower(strings.TrimSpace(input.From)) {
	case "", "today":
		from = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location)
	case "tomorrow":
		next := now.AddDate(0, 0, 1)
		from = time.Date(next.Year(), next.Month(), next.Day(), 0, 0, 0, 0, location)
	default:
		parsed, parseErr := time.ParseInLocation("2006-01-02", strings.TrimSpace(input.From), location)
		if parseErr != nil {
			return calendarOutput{}, toolkitmcp.Faultf("from must be today, tomorrow or YYYY-MM-DD")
		}
		from = parsed
	}
	days := input.Days
	if days == 0 {
		days = 1
	}
	if days < 1 || days > 14 {
		return calendarOutput{}, toolkitmcp.Faultf("days must be between 1 and 14")
	}
	until := from.AddDate(0, 0, days)
	events, err := t.backend(cfg).Calendar(ctx, teams.CalendarOptions{
		From:        from,
		Until:       until,
		Limit:       50,
		IncludeBody: input.IncludeBody,
	})
	if err != nil {
		return calendarOutput{}, err
	}
	items := make([]calendarItem, 0, len(events))
	for _, event := range events {
		organizer := event.Organizer.Name
		if organizer == "" {
			organizer = event.Organizer.Address
		}
		item := calendarItem{
			Subject:   event.Subject,
			Start:     formatEventTime(event.Start.DateTime, location),
			End:       formatEventTime(event.End.DateTime, location),
			Organizer: organizer,
			Location:  event.Location,
			Response:  event.Response,
		}
		if input.IncludeLink {
			item.JoinURL = event.JoinURL
		}
		if input.IncludeBody {
			item.Body = event.Body
		}
		items = append(items, item)
	}
	truncated := len(events) >= 50
	hint := ""
	if truncated {
		hint = "more events may exist; narrow the date range"
	}
	return fitResult(items, func(items []calendarItem, truncated bool, hint string) calendarOutput {
		if items == nil {
			items = make([]calendarItem, 0)
		}
		return calendarOutput{Events: items, Truncated: truncated, Hint: hint}
	}, truncated, hint, "narrow the date range or use fewer days", false), nil
}

func formatEventTime(value string, location *time.Location) string {
	if value == "" {
		return ""
	}
	for _, layout := range []string{"2006-01-02T15:04:05.999999999", "2006-01-02T15:04:05", "2006-01-02T15:04"} {
		if parsed, err := time.ParseInLocation(layout, value, location); err == nil {
			return parsed.Format(time.RFC3339)
		}
	}
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed.In(location).Format(time.RFC3339)
	}
	return value
}
