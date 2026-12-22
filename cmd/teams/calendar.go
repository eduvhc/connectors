package main

import (
	"context"
	"fmt"
	"time"

	teams "github.com/eduvhc/teams-stuff"
)

func calendarCommand(ctx context.Context, args []string) int {
	fs, asJSON := newFlags("calendar")
	fromFlag := fs.String(fromFlag, "today", "start: now, today, tomorrow, YYYY-MM-DD, or a time")
	days := fs.Int(daysFlag, teams.DefaultCalendarDays, "number of days")
	limit := fs.Int(limitFlag, teams.DefaultCalendarLimit, "maximum events")
	zoneFlag := fs.String(timezoneFlag, "", "IANA time zone")
	if fs.Parse(args) != nil {
		return 2
	}
	if *days <= 0 {
		fmt.Fprintf(stderr, readFailedFmt+"\n", "--days must be positive")
		return 2
	}
	cfg := teams.DefaultConfig()
	if *zoneFlag != "" {
		cfg.TimeZone = *zoneFlag
	}
	location, err := time.LoadLocation(cfg.TimeZone)
	if err != nil {
		fmt.Fprintf(stderr, readFailedFmt+"\n", "unknown time zone: "+cfg.TimeZone)
		return 2
	}
	now := time.Now().In(location)
	from, err := parseWhen(*fromFlag, location, now)
	if err != nil {
		fmt.Fprintf(stderr, readFailedFmt+"\n", err)
		return 2
	}
	until := from.AddDate(0, 0, *days)
	if *fromFlag == "now" {
		until = now.Add(time.Duration(*days) * 24 * time.Hour)
	}
	events, err := teams.NewClient(cfg).Calendar(ctx, teams.CalendarOptions{From: from, Until: until, Limit: *limit})
	if err != nil {
		return readError(err)
	}
	if *asJSON {
		writeJSON(events)
		return 0
	}
	if len(events) == 0 {
		fmt.Fprintln(stdout, "No calendar events found.")
		return 0
	}
	for _, event := range events {
		header := event.Subject
		if header == "" {
			header = "(no subject)"
		}
		timeText := shortGraphTime(event.Start.DateTime)
		if event.IsAllDay {
			timeText += " all day"
		} else if end := event.End.DateTime; end != "" {
			if len(timeText) >= 10 && len(end) >= 10 && timeText[:10] == end[:10] {
				timeText += "-" + clockPart(end)
			} else {
				timeText += "-" + shortGraphTime(end)
			}
		}
		fmt.Fprintf(stdout, "%s  %s", timeText, header)
		if event.Location != "" {
			fmt.Fprintf(stdout, " @ %s", event.Location)
		}
		if event.Organizer.Name != "" {
			fmt.Fprintf(stdout, " (%s)", event.Organizer.Name)
		}
		fmt.Fprintln(stdout)
		if event.Online && event.JoinURL != "" {
			fmt.Fprintln(stdout, "  join: "+event.JoinURL)
		}
		fmt.Fprintln(stdout, "  id: "+event.ID)
	}
	return 0
}
