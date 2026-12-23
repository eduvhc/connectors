package cli

import (
	"context"
	"fmt"
	"time"

	"github.com/eduvhc/connectors/kit/cliapp"
	"github.com/eduvhc/connectors/teams/client"
)

func (a *App) calendarCommand(ctx context.Context, args []string) int {
	fs, asJSON := a.newFlags("calendar")
	fromFlag := fs.String(fromFlag, "today", "start: now, today, tomorrow, YYYY-MM-DD, or a time")
	days := fs.Int(daysFlag, client.DefaultCalendarDays, "number of days")
	limit := fs.Int(limitFlag, client.DefaultCalendarLimit, "maximum events")
	zoneFlag := fs.String(timezoneFlag, "", "IANA time zone")
	if fs.Parse(args) != nil {
		return 2
	}
	if *days <= 0 {
		fmt.Fprintf(a.err, readFailedFmt+"\n", "--days must be positive")
		return 2
	}
	cfg := client.DefaultConfig()
	if *zoneFlag != "" {
		cfg.TimeZone = *zoneFlag
	}
	location, err := time.LoadLocation(cfg.TimeZone)
	if err != nil {
		fmt.Fprintf(a.err, readFailedFmt+"\n", "unknown time zone: "+cfg.TimeZone)
		return 2
	}
	now := time.Now().In(location)
	from, err := cliapp.ParseWhen(*fromFlag, location, now)
	if err != nil {
		fmt.Fprintf(a.err, readFailedFmt+"\n", err)
		return 2
	}
	until := from.AddDate(0, 0, *days)
	if *fromFlag == "now" {
		until = now.Add(time.Duration(*days) * 24 * time.Hour)
	}
	events, err := a.client(cfg).Calendar(ctx, client.CalendarOptions{From: from, Until: until, Limit: *limit})
	if err != nil {
		return a.readError(err)
	}
	if *asJSON {
		a.writeJSON(events)
		return 0
	}
	if len(events) == 0 {
		fmt.Fprintln(a.out, "No calendar events found.")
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
		fmt.Fprintf(a.out, "%s  %s", timeText, header)
		if event.Location != "" {
			fmt.Fprintf(a.out, " @ %s", event.Location)
		}
		if event.Organizer.Name != "" {
			fmt.Fprintf(a.out, " (%s)", event.Organizer.Name)
		}
		fmt.Fprintln(a.out)
		if event.Online && event.JoinURL != "" {
			fmt.Fprintln(a.out, "  join: "+event.JoinURL)
		}
		fmt.Fprintln(a.out, "  id: "+event.ID)
	}
	return 0
}
