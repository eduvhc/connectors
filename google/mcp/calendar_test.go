package mcp

import (
	"strings"
	"testing"
)

func TestCalendarEventsAcrossCalendars(t *testing.T) {
	fake, session := newHarness(t, map[string]func(fakeCall) string{
		"calendar.calendarList.list": func(fakeCall) string {
			return `{"items":[{"id":"me@x","summary":"Me","primary":true},{"id":"fam","summary":"Family","selected":true},{"id":"pt#holiday@group.v.calendar.google.com","selected":true},{"id":"hidden","hidden":true,"selected":true}]}`
		},
		"calendar.events.list": func(c fakeCall) string {
			if c.Params["calendarId"] == "fam" {
				return `{"items":[{"id":"f1","summary":"Jantar","start":{"dateTime":"2026-12-23T20:00:00Z"},"end":{"dateTime":"2026-12-23T22:00:00Z"},"organizer":{"email":"mae@x"},"attendees":[{"email":"me@x","self":true,"responseStatus":"needsAction"}]}]}`
			}
			return `{"items":[{"id":"p1","summary":"Dentista","start":{"dateTime":"2026-12-23T09:00:00Z"},"end":{"dateTime":"2026-12-23T09:30:00Z"},"organizer":{"self":true},"hangoutLink":"https://meet"},{"id":"gone","status":"cancelled","start":{"date":"2026-12-23"}}]}`
		},
	})
	text, isError := call(t, session, "calendar_events", map[string]any{"from": "today"})
	if isError {
		t.Fatal(text)
	}
	out := decode[calendarEventsOutput](t, text)
	if len(out.Events) != 2 || out.Events[0].ID != "p1" || !out.Events[0].Meet || out.Events[0].Organizer != "" || out.Events[0].Calendar != "" {
		t.Fatalf("out = %+v", out)
	}
	if e := out.Events[1]; e.Calendar != "Family" || e.Response != "needsAction" || e.Organizer != "mae@x" || e.Start != "2026-12-23 20:00" {
		t.Fatalf("family = %+v", e)
	}
	lists := fake.find("calendar.events.list")
	if len(lists) != 2 || lists[0].Params["timeMin"] != "2026-12-23T00:00:00Z" || lists[0].Params["timeMax"] != "2026-12-24T00:00:00Z" {
		t.Fatalf("lists = %+v", lists)
	}
}

func TestCalendarWrite(t *testing.T) {
	fake, session := newHarness(t, map[string]func(fakeCall) string{
		"calendar.events.insert": func(c fakeCall) string {
			return `{"id":"n1","summary":"Dentista","start":{"dateTime":"2026-12-30T10:00:00Z"},"end":{"dateTime":"2026-12-30T11:00:00Z"}}`
		},
		"calendar.events.get": func(fakeCall) string {
			return `{"attendees":[{"email":"ana@x","responseStatus":"accepted"},{"email":"me@x","self":true,"responseStatus":"needsAction"}]}`
		},
		"calendar.events.patch": func(fakeCall) string { return `{"id":"e1"}` },
	})
	if text, isError := call(t, session, "calendar_write", map[string]any{"summary": "Dentista", "start": "2026-12-30 10:00"}); isError {
		t.Fatal(text)
	}
	insert := fake.find("calendar.events.insert")[0]
	start := insert.Body["start"].(map[string]any)
	end := insert.Body["end"].(map[string]any)
	if start["dateTime"] != "2026-12-30T10:00:00" || end["dateTime"] != "2026-12-30T11:00:00" || start["timeZone"] != "Europe/Lisbon" || insert.Params["sendUpdates"] != "none" {
		t.Fatalf("insert = %+v", insert)
	}
	if text, isError := call(t, session, "calendar_write", map[string]any{"event_id": "e1", "response": "declined"}); isError {
		t.Fatal(text)
	}
	attendees := fake.find("calendar.events.patch")[0].Body["attendees"].([]any)
	if len(attendees) != 2 || attendees[1].(map[string]any)["responseStatus"] != "declined" || attendees[0].(map[string]any)["responseStatus"] != "accepted" {
		t.Fatalf("attendees = %+v", attendees)
	}
	if text, isError := call(t, session, "calendar_write", map[string]any{"summary": "x", "start": "2026-12-30 10:00", "end": "2026-12-30 09:00"}); !isError || !strings.Contains(text, "after start") {
		t.Fatalf("bad range = %v %s", isError, text)
	}
}
