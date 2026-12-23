package cli

import (
	"errors"
	"strings"
	"testing"

	"github.com/eduvhc/connectors/teams/client"
)

func TestCalendarOutput(t *testing.T) {
	backend := &fakeBackend{events: []client.CalendarEvent{
		{ID: "e1", Subject: "Standup", Start: client.TimePoint{DateTime: "2026-03-02T09:00:00"}, End: client.TimePoint{DateTime: "2026-03-02T09:15:00"}, Location: "Room 1", Organizer: client.Organizer{Name: "Ana"}, Online: true, JoinURL: "https://join"},
		{ID: "e2", Start: client.TimePoint{DateTime: "2026-03-03T00:00:00"}, End: client.TimePoint{DateTime: "2026-03-04T00:00:00"}, IsAllDay: true},
		{ID: "e3", Subject: "Trip", Start: client.TimePoint{DateTime: "2026-03-05T09:00:00"}, End: client.TimePoint{DateTime: "2026-03-06T09:00:00"}},
	}}
	harness := newHarness(backend, nil)
	if code := harness.run("calendar", "--timezone", "UTC"); code != 0 {
		t.Fatalf("calendar = %d err=%q", code, harness.err.String())
	}
	for _, want := range []string{"2026-03-02 09:00-09:15  Standup @ Room 1 (Ana)", "join: https://join", "(no subject)", "all day", "2026-03-05 09:00-2026-03-06 09:00"} {
		if !strings.Contains(harness.out.String(), want) {
			t.Fatalf("missing %q in %q", want, harness.out.String())
		}
	}
	if code := harness.run("calendar", "--json", "--from", "now", "--timezone", "UTC"); code != 0 || !strings.Contains(harness.out.String(), `"id": "e1"`) {
		t.Fatalf("json = %d %q", code, harness.out.String())
	}
	backend.events = nil
	if code := harness.run("calendar", "--timezone", "UTC"); code != 0 || !strings.Contains(harness.out.String(), "No calendar events found.") {
		t.Fatalf("empty = %d %q", code, harness.out.String())
	}
	for name, args := range map[string][]string{
		"days":     {"calendar", "--days", "0"},
		"zone":     {"calendar", "--timezone", "Mars/Base"},
		"from":     {"calendar", "--from", "whenever", "--timezone", "UTC"},
		"bad flag": {"calendar", "--nope"},
	} {
		if code := harness.run(args...); code != 2 {
			t.Fatalf("%s = %d", name, code)
		}
	}
	backend.readErr = errors.New("graph down")
	if code := harness.run("calendar", "--timezone", "UTC"); code != 1 || !strings.Contains(harness.err.String(), "graph down") {
		t.Fatalf("error = %d %q", code, harness.err.String())
	}
}

func TestChannelsOutput(t *testing.T) {
	backend := &fakeBackend{channels: []client.Channel{
		{ID: "c1", TeamName: "Eng", DisplayName: "General", MembershipType: "standard"},
		{ID: "c2", TeamName: "Eng", DisplayName: "Secret", MembershipType: "private"},
		{ID: "c3", TeamName: "Ops", DisplayName: "Alerts"},
	}}
	harness := newHarness(backend, nil)
	if code := harness.run("channels"); code != 0 || strings.Count(harness.out.String(), "Eng\n") != 1 || !strings.Contains(harness.out.String(), "Alerts [standard]") {
		t.Fatalf("channels = %d %q", code, harness.out.String())
	}
	if code := harness.run("channels", "secret"); code != 0 || strings.Contains(harness.out.String(), "General") || !strings.Contains(harness.out.String(), "[private]") {
		t.Fatalf("filtered = %d %q", code, harness.out.String())
	}
	if code := harness.run("channels", "--json", "nothing-matches"); code != 0 || strings.TrimSpace(harness.out.String()) != "null" {
		t.Fatalf("json = %d %q", code, harness.out.String())
	}
	if code := harness.run("channels", "nothing-matches"); code != 0 || !strings.Contains(harness.out.String(), "No channels found.") {
		t.Fatalf("none = %d %q", code, harness.out.String())
	}
	backend.readErr = errors.New("graph down")
	if code := harness.run("channels"); code != 1 {
		t.Fatalf("error = %d", code)
	}
}

func TestChatsOutput(t *testing.T) {
	backend := &fakeBackend{chats: []client.Conversation{
		{ID: "19:a@thread.v2", Topic: "Project", LastMessage: &client.MessagePreview{Text: "see you", Time: "2026-03-02T09:00:00Z"}},
		{ID: "19:b@thread.v2", Members: []string{"Ana", "Bo"}},
		{ID: "19:c@thread.v2"},
	}}
	harness := newHarness(backend, nil)
	if code := harness.run("chats", "-n", "3"); code != 0 {
		t.Fatalf("chats = %d err=%q", code, harness.err.String())
	}
	for _, want := range []string{"Project  | see you", "Ana, Bo", "19:c@thread.v2"} {
		if !strings.Contains(harness.out.String(), want) {
			t.Fatalf("missing %q in %q", want, harness.out.String())
		}
	}
	backend.chats = nil
	if code := harness.run("chats"); code != 0 || !strings.Contains(harness.out.String(), "No chats found.") {
		t.Fatalf("empty = %d %q", code, harness.out.String())
	}
	if code := harness.run("chats", "extra"); code != 2 {
		t.Fatalf("positional = %d", code)
	}
	backend.readErr = errors.New("chat down")
	if code := harness.run("chats", "--json"); code != 1 {
		t.Fatalf("error = %d", code)
	}
}

func TestPresenceStatusOutput(t *testing.T) {
	backend := &fakeBackend{presence: &client.PresenceStatus{
		Availability: "Available", Activity: "Available", OutOfOffice: true,
		Forced: &client.PresenceOverride{Availability: "Away"},
	}}
	harness := newHarness(backend, nil)
	if code := harness.run("presence", "status"); code != 0 || !strings.Contains(harness.out.String(), "Teams shows Available (Available), preferred Away, out of office") {
		t.Fatalf("status = %d %q", code, harness.out.String())
	}
	if code := harness.run("presence", "status", "--json"); code != 0 || !strings.Contains(harness.out.String(), `"availability": "Available"`) {
		t.Fatalf("json = %d %q", code, harness.out.String())
	}
	if code := harness.run("presence", "bogus"); code != 2 {
		t.Fatalf("bogus = %d", code)
	}
	backend.readErr = errors.New("presence down")
	if code := harness.run("presence", "status"); code != 1 {
		t.Fatalf("error = %d", code)
	}
}

func TestMessagesTruncationWarningAndShortTimes(t *testing.T) {
	backend := &fakeBackend{result: client.MessageResult{
		Messages: []client.Message{{ID: "m1", SenderName: "Ana", Text: "hi", Time: "2026-03-02T09:00:00Z"}},
		Scanned:  500, Truncated: true,
	}}
	harness := newHarness(backend, nil)
	if code := harness.run("messages", "19:a@thread.v2"); code != 0 || !strings.Contains(harness.err.String(), "stopped after scanning 500 messages") || !strings.Contains(harness.out.String(), "Ana") {
		t.Fatalf("messages = %d out=%q err=%q", code, harness.out.String(), harness.err.String())
	}
	if shortTime("") != "" || shortTime("not a time") != "not a time" || clockPart("09") != "09" || shortGraphTime("plain") != "plain" {
		t.Fatal("format helpers changed behaviour")
	}
}
