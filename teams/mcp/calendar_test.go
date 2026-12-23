package mcp_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/eduvhc/connectors/kit/mcpserver"
	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
	"github.com/eduvhc/connectors/teams/internal/cache/sqlite"
	servermcp "github.com/eduvhc/connectors/teams/mcp"
)

func TestCalendarDefaultsCapsAndBody(t *testing.T) {
	fake := &fakeBackend{calendarEvents: []client.CalendarEvent{{
		Subject:   "Standup",
		Start:     client.TimePoint{DateTime: "2026-07-01T09:00:00.0000000", TimeZone: "Europe/Lisbon"},
		End:       client.TimePoint{DateTime: "2026-07-01T09:30:00.0000000", TimeZone: "Europe/Lisbon"},
		Organizer: client.Organizer{Name: "Ana"},
		Location:  "Room 1",
		JoinURL:   "https://teams.example/join",
		Response:  "accepted",
		Body:      "Agenda",
	}}}
	harness := newTestServer(t, fake)
	text, isError := harness.call(t, "calendar", map[string]any{})
	if isError {
		t.Fatalf("calendar error: %s", text)
	}
	output := decode[map[string]any](t, text)
	events, _ := output["events"].([]any)
	if len(events) != 1 {
		t.Fatalf("events = %s", text)
	}
	options := fake.calendarOptions[len(fake.calendarOptions)-1]
	if options.Limit != 50 || options.IncludeBody || options.From.Day() != 23 || options.Until.Sub(options.From) != 24*time.Hour {
		t.Fatalf("calendar options = %+v", options)
	}
	event := events[0].(map[string]any)
	if event["subject"] != "Standup" || event["organizer"] != "Ana" || event["response"] != "accepted" {
		t.Fatalf("event = %+v", event)
	}
	if _, exists := event["body"]; exists {
		t.Fatalf("body should be omitted: %+v", event)
	}
	if _, exists := event["joinUrl"]; exists {
		t.Fatalf("join link should be omitted: %+v", event)
	}

	text, isError = harness.call(t, "calendar", map[string]any{
		"from":         "2026-07-01",
		"days":         "2",
		"timezone":     "Europe/Lisbon",
		"include_body": true,
		"include_link": true,
	})
	if isError {
		t.Fatalf("calendar explicit error: %s", text)
	}
	output = decode[map[string]any](t, text)
	events, _ = output["events"].([]any)
	event = events[0].(map[string]any)
	if event["start"] != "2026-07-01T09:00:00+01:00" || event["end"] != "2026-07-01T09:30:00+01:00" || event["body"] != "Agenda" || event["joinUrl"] != "https://teams.example/join" {
		t.Fatalf("explicit event = %+v", event)
	}
	options = fake.calendarOptions[len(fake.calendarOptions)-1]
	if !options.IncludeBody || options.Until.Sub(options.From) != 48*time.Hour {
		t.Fatalf("explicit options = %+v", options)
	}

	for _, test := range []struct {
		arguments map[string]any
		want      string
	}{
		{map[string]any{"from": "next week"}, "today, tomorrow, yesterday or YYYY-MM-DD"},
		{map[string]any{"days": 15}, "between 1 and 14"},
		{map[string]any{"timezone": "Mars/Olympus"}, "IANA time zone"},
	} {
		text, isError = harness.call(t, "calendar", test.arguments)
		if !isError || !strings.Contains(text, test.want) {
			t.Fatalf("calendar %+v = %v %s", test.arguments, isError, text)
		}
	}

	fifty := make([]client.CalendarEvent, 50)
	for index := range fifty {
		fifty[index] = client.CalendarEvent{Subject: "Event", Start: client.TimePoint{DateTime: "2026-07-01T09:00:00"}, End: client.TimePoint{DateTime: "2026-07-01T10:00:00"}}
	}
	fake.calendarEvents = fifty
	text, isError = harness.call(t, "calendar", map[string]any{"from": "2026-07-01", "timezone": "Europe/Lisbon"})
	if isError {
		t.Fatalf("fifty events error: %s", text)
	}
	output = decode[map[string]any](t, text)
	if output["truncated"] != true || !strings.Contains(output["hint"].(string), "narrow") {
		t.Fatalf("fifty output = %s", text)
	}
}

func TestCalendarUsesRealClockWhenConfigNowIsNil(t *testing.T) {
	fake := &fakeBackend{calendarEvents: []client.CalendarEvent{{Subject: "Now", Start: client.TimePoint{DateTime: "2026-12-23T09:00:00"}, End: client.TimePoint{DateTime: "2026-12-23T10:00:00"}}}}
	path := filepath.Join(t.TempDir(), "cache", "cache.db")
	cfg := client.DefaultConfig()
	cfg.DataDir = filepath.Dir(path)
	cfg.TimeZone = "Europe/Lisbon"
	cfg.Now = nil
	server := servermcp.NewServer(servermcp.Options{
		Version:       "test",
		Config:        func() client.Config { return cfg },
		Client:        func(client.Config) servermcp.Backend { return fake },
		OpenStore:     func(client.Config) (app.Store, error) { return sqlite.Open(path) },
		OpenReadStore: func(client.Config) (app.Store, error) { return sqlite.OpenReadOnly(path) },
		SafeError:     servermcp.SafeError,
	})
	t.Setenv("TMS_MCP_TEST_TOKEN", "secret-token-for-tests")
	handler, err := server.HTTPHandler(mcpserver.HTTPOptions{TokenEnv: "TMS_MCP_TEST_TOKEN"})
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	client := sdk.NewClient(&sdk.Implementation{Name: "test-client", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &sdk.StreamableClientTransport{
		Endpoint:             httpServer.URL + "/mcp",
		HTTPClient:           &http.Client{Transport: bearerTransport{token: "secret-token-for-tests"}},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	result, err := session.CallTool(context.Background(), &sdk.CallToolParams{Name: "calendar", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("calendar error: %+v", result)
	}
	if len(fake.calendarOptions) != 1 {
		t.Fatalf("calendar options = %+v", fake.calendarOptions)
	}
}
