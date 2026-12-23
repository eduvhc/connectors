package mcp

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/eduvhc/connectors/google/client"
	"github.com/eduvhc/connectors/kit/mcpserver"
)

type calendarWriteInput struct {
	EventID     string   `json:"event_id,omitempty" jsonschema:"change this event; omit to create one"`
	CalendarID  string   `json:"calendar_id,omitempty" jsonschema:"default primary"`
	Summary     string   `json:"summary,omitempty"`
	Start       string   `json:"start,omitempty" jsonschema:"YYYY-MM-DD HH:MM local time, or YYYY-MM-DD for all day"`
	End         string   `json:"end,omitempty" jsonschema:"same format; default one hour or one day after start"`
	Location    string   `json:"location,omitempty"`
	Description string   `json:"description,omitempty"`
	Attendees   []string `json:"attendees,omitempty" jsonschema:"emails to invite"`
	Response    string   `json:"response,omitempty" jsonschema:"accepted, declined or tentative, to answer an invitation"`
	Notify      bool     `json:"notify,omitempty" jsonschema:"email the guests about the change"`
}

type calendarWriteOutput struct {
	ID      string `json:"id"`
	Summary string `json:"summary"`
	Start   string `json:"start"`
	End     string `json:"end"`
}

func (t *Tools) calendarWrite(ctx context.Context, input calendarWriteInput) (calendarWriteOutput, error) {
	calendarID := firstNonEmpty(input.CalendarID, "primary")
	sendUpdates := "none"
	if input.Notify {
		sendUpdates = "all"
	}
	fields := "id,summary,start,end"
	if response := strings.ToLower(strings.TrimSpace(input.Response)); response != "" {
		if !slices.Contains([]string{"accepted", "declined", "tentative"}, response) {
			return calendarWriteOutput{}, mcpserver.Faultf("response must be accepted, declined or tentative")
		}
		if input.EventID == "" {
			return calendarWriteOutput{}, mcpserver.Faultf("event_id is required to answer an invitation")
		}
		var current event
		if err := t.gws.Do(ctx, client.Call{Service: "calendar", Resource: "events", Method: "get",
			Params: map[string]any{"calendarId": calendarID, "eventId": input.EventID, "fields": "attendees"}}, &current); err != nil {
			return calendarWriteOutput{}, err
		}
		found := false
		for index := range current.Attendees {
			if current.Attendees[index].Self {
				current.Attendees[index].ResponseStatus = response
				found = true
			}
		}
		if !found {
			return calendarWriteOutput{}, mcpserver.Faultf("the user is not a guest of this event")
		}
		var patched event
		err := t.gws.Do(ctx, client.Call{Service: "calendar", Resource: "events", Method: "patch",
			Params: map[string]any{"calendarId": calendarID, "eventId": input.EventID, "sendUpdates": "all", "fields": fields},
			Body:   map[string]any{"attendees": current.Attendees}}, &patched)
		return t.writeOutput(patched), err
	}
	body := map[string]any{}
	if s := strings.TrimSpace(input.Summary); s != "" {
		body["summary"] = s
	}
	if s := strings.TrimSpace(input.Location); s != "" {
		body["location"] = s
	}
	if s := strings.TrimSpace(input.Description); s != "" {
		body["description"] = s
	}
	if len(input.Attendees) > 0 {
		list := make([]attendee, 0, len(input.Attendees))
		for _, email := range input.Attendees {
			if email = strings.TrimSpace(email); email != "" {
				list = append(list, attendee{Email: email})
			}
		}
		body["attendees"] = list
	}
	if strings.TrimSpace(input.Start) != "" {
		start, end, err := t.eventRange(input.Start, input.End)
		if err != nil {
			return calendarWriteOutput{}, err
		}
		body["start"], body["end"] = start, end
	} else if strings.TrimSpace(input.End) != "" {
		return calendarWriteOutput{}, mcpserver.Faultf("give start together with end")
	}
	var written event
	if input.EventID == "" {
		if body["summary"] == nil || body["start"] == nil {
			return calendarWriteOutput{}, mcpserver.Faultf("summary and start are required to create an event")
		}
		err := t.gws.Do(ctx, client.Call{Service: "calendar", Resource: "events", Method: "insert",
			Params: map[string]any{"calendarId": calendarID, "sendUpdates": sendUpdates, "fields": fields}, Body: body}, &written)
		return t.writeOutput(written), err
	}
	if len(body) == 0 {
		return calendarWriteOutput{}, mcpserver.Faultf("nothing to change")
	}
	err := t.gws.Do(ctx, client.Call{Service: "calendar", Resource: "events", Method: "patch",
		Params: map[string]any{"calendarId": calendarID, "eventId": input.EventID, "sendUpdates": sendUpdates, "fields": fields}, Body: body}, &written)
	return t.writeOutput(written), err
}

func (t *Tools) writeOutput(e event) calendarWriteOutput {
	return calendarWriteOutput{ID: e.ID, Summary: e.Summary, Start: t.eventTime(e.Start), End: t.eventTime(e.End)}
}

func (t *Tools) eventRange(startText, endText string) (eventTime, eventTime, error) {
	zone := t.location.String()
	startText, endText = strings.TrimSpace(startText), strings.TrimSpace(endText)
	if day, err := time.ParseInLocation("2006-01-02", startText, t.location); err == nil {
		end := day.AddDate(0, 0, 1)
		if endText != "" {
			parsed, err := time.ParseInLocation("2006-01-02", endText, t.location)
			if err != nil {
				return eventTime{}, eventTime{}, mcpserver.Faultf("end must be YYYY-MM-DD for an all-day event")
			}
			end = parsed.AddDate(0, 0, 1)
		}
		return eventTime{Date: day.Format("2006-01-02")}, eventTime{Date: end.Format("2006-01-02")}, nil
	}
	start, err := parseLocal(startText, t.location)
	if err != nil {
		return eventTime{}, eventTime{}, err
	}
	end := start.Add(time.Hour)
	if endText != "" {
		if end, err = parseLocal(endText, t.location); err != nil {
			return eventTime{}, eventTime{}, err
		}
	}
	if !end.After(start) {
		return eventTime{}, eventTime{}, mcpserver.Faultf("end must be after start")
	}
	layout := "2006-01-02T15:04:05"
	return eventTime{DateTime: start.Format(layout), TimeZone: zone}, eventTime{DateTime: end.Format(layout), TimeZone: zone}, nil
}

func parseLocal(value string, location *time.Location) (time.Time, error) {
	for _, layout := range []string{"2006-01-02 15:04", "2006-01-02T15:04", "2006-01-02T15:04:05"} {
		if parsed, err := time.ParseInLocation(layout, value, location); err == nil {
			return parsed, nil
		}
	}
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed.In(location), nil
	}
	return time.Time{}, mcpserver.Faultf("times must be YYYY-MM-DD HH:MM, got %q", value)
}
