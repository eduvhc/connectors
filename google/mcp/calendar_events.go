package mcp

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/eduvhc/connectors/kit/mcpserver"

	"github.com/eduvhc/connectors/google/client"
	"github.com/eduvhc/connectors/kit/command"
	"github.com/eduvhc/connectors/kit/text"
)

type calendarEventsInput struct {
	From  string `json:"from,omitempty" jsonschema:"today, tomorrow, yesterday or YYYY-MM-DD"`
	Days  int    `json:"days,omitempty" jsonschema:"days, 1 to 31, default 1"`
	Query string `json:"query,omitempty" jsonschema:"words to match"`
}

type eventItem struct {
	ID        string `json:"id"`
	Calendar  string `json:"calendar,omitempty"`
	Summary   string `json:"summary"`
	Start     string `json:"start"`
	End       string `json:"end"`
	Location  string `json:"location,omitempty"`
	Organizer string `json:"organizer,omitempty"`
	Response  string `json:"response,omitempty"`
	Meet      bool   `json:"meet,omitempty"`
}

type calendarEventsOutput struct {
	Events    []eventItem `json:"events"`
	Truncated bool        `json:"truncated,omitempty"`
}

func (t *Tools) calendarEvents(ctx context.Context, input calendarEventsInput) (calendarEventsOutput, error) {
	from, err := t.day(input.From)
	if err != nil {
		return calendarEventsOutput{}, err
	}
	days := mcpserver.Limit(input.Days, 1, 31)
	until := from.AddDate(0, 0, days)
	entries, err := t.calendars(ctx)
	if err != nil {
		return calendarEventsOutput{}, err
	}
	lists, err := command.Parallel(ctx, entries, parallelCalls, func(ctx context.Context, entry calendarEntry) ([]eventItem, error) {
		params := map[string]any{"calendarId": entry.ID, "timeMin": from.Format(time.RFC3339), "timeMax": until.Format(time.RFC3339),
			"singleEvents": true, "orderBy": "startTime", "maxResults": 100, "timeZone": t.location.String(),
			"fields": "items(id,summary,start,end,location,hangoutLink,status,organizer(email,displayName,self),attendees(email,self,responseStatus))"}
		if q := strings.TrimSpace(input.Query); q != "" {
			params["q"] = q
		}
		var listed struct {
			Items []event `json:"items"`
		}
		if err := t.gws.Do(ctx, client.Call{Service: "calendar", Resource: "events", Method: "list", Params: params}, &listed); err != nil {
			return nil, err
		}
		items := make([]eventItem, 0, len(listed.Items))
		for _, e := range listed.Items {
			if e.Status == "cancelled" {
				continue
			}
			item := eventItem{ID: e.ID, Summary: text.Cut(e.Summary, 120), Start: t.eventTime(e.Start), End: t.eventTime(e.End),
				Location: text.Cut(e.Location, 80), Meet: e.HangoutLink != ""}
			if !entry.Primary {
				item.Calendar = entry.Summary
			}
			if !e.Organizer.Self {
				item.Organizer = firstNonEmpty(e.Organizer.DisplayName, e.Organizer.Email)
			}
			for _, a := range e.Attendees {
				if a.Self && a.ResponseStatus != "accepted" {
					item.Response = a.ResponseStatus
				}
			}
			items = append(items, item)
		}
		return items, nil
	})
	if err != nil {
		return calendarEventsOutput{}, err
	}
	all := []eventItem{}
	for _, items := range lists {
		all = append(all, items...)
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].Start < all[j].Start })
	return mcpserver.Fit(all, maxResultBytes, false, func(kept []eventItem, truncated bool) calendarEventsOutput {
		return calendarEventsOutput{Events: kept, Truncated: truncated}
	}), nil
}
