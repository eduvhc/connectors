package client

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestChannelsTeamsGraphPagination(t *testing.T) {
	m := newTestMicrosoft(t)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer graph-token" {
			http.Error(w, "bad graph token", http.StatusUnauthorized)
			return
		}
		if !strings.Contains(r.Header.Get("Prefer"), `outlook.timezone="UTC"`) {
			http.Error(w, "missing prefer", http.StatusBadRequest)
			return
		}
		switch r.URL.Path {
		case "/graph/me/joinedTeams":
			if r.URL.Query().Get("page") == "2" {
				writeTestJSON(w, map[string]any{"value": []map[string]any{{"id": "t2", "displayName": "Alpha"}}})
			} else {
				writeTestJSON(w, map[string]any{
					"value":           []map[string]any{{"id": "t1", "displayName": "Beta"}},
					"@odata.nextLink": m.base + "/graph/me/joinedTeams?page=2",
				})
			}
		case "/graph/teams/t1/channels":
			if r.URL.Query().Get("page") == "2" {
				writeTestJSON(w, map[string]any{"value": []map[string]any{{"id": "c2", "displayName": "General"}}})
			} else {
				writeTestJSON(w, map[string]any{
					"value":           []map[string]any{{"id": "c1", "displayName": "Projects", "membershipType": "private"}},
					"@odata.nextLink": m.base + "/graph/teams/t1/channels?page=2",
				})
			}
		case "/graph/teams/t2/channels":
			writeTestJSON(w, map[string]any{"value": []map[string]any{{"id": "c3", "displayName": "Random"}}})
		default:
			http.NotFound(w, r)
		}
	})
	m.setHandler(handler)
	cfg := testConfig(m)
	cfg.DataDir = t.TempDir()
	seedToken(t, cfg, TokenDocument{RefreshToken: "refresh-0", ClientID: DefaultClientID})
	client := NewClient(cfg)
	channels, err := client.Channels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(channels) != 3 {
		t.Fatalf("expected 3 channels, got %+v", channels)
	}
	if channels[0].TeamName != "Alpha" || channels[0].ID != "c3" || channels[1].TeamName != "Beta" || channels[1].ID != "c2" || channels[2].ID != "c1" {
		t.Fatalf("channels not attached or sorted: %+v", channels)
	}
	if channels[2].MembershipType != "private" || channels[2].TeamID != "t1" {
		t.Fatalf("channel fields missing: %+v", channels[2])
	}
}

func TestCalendarPaginationRetryAndPrefer(t *testing.T) {
	m := newTestMicrosoft(t)
	calendarRequests := atomic.Int32{}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/graph/me/calendarView" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer graph-token" {
			http.Error(w, "bad graph token", http.StatusUnauthorized)
			return
		}
		if !strings.Contains(r.Header.Get("Prefer"), `outlook.timezone="UTC"`) {
			http.Error(w, "missing prefer", http.StatusBadRequest)
			return
		}
		if r.URL.Query().Get("startDateTime") == "" || r.URL.Query().Get("endDateTime") == "" {
			http.Error(w, "missing window", http.StatusBadRequest)
			return
		}
		if strings.HasSuffix(r.URL.Query().Get("$select"), ",body") {
			writeTestJSON(w, map[string]any{"value": []map[string]any{{
				"id": "e-body", "subject": "With body",
				"start": map[string]any{"dateTime": "2026-12-22T09:00:00.0000000", "timeZone": "UTC"},
				"end":   map[string]any{"dateTime": "2026-12-22T09:30:00.0000000", "timeZone": "UTC"},
				"body":  map[string]any{"content": "<p>Full agenda</p>"},
			}}})
			return
		}
		calendarRequests.Add(1)
		if r.URL.Query().Get("page") == "2" {
			if calendarRequests.Load() == 2 {
				w.Header().Set("Retry-After", "0")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			writeTestJSON(w, map[string]any{"value": []map[string]any{
				{"id": "e2", "subject": "Later", "start": map[string]any{"dateTime": "2026-12-23T10:00:00.0000000", "timeZone": "UTC"}, "end": map[string]any{"dateTime": "2026-12-23T11:00:00.0000000", "timeZone": "UTC"}},
			}})
			return
		}
		writeTestJSON(w, map[string]any{
			"value": []map[string]any{
				{
					"id":             "e1",
					"subject":        "Standup",
					"start":          map[string]any{"dateTime": "2026-12-22T09:00:00.0000000", "timeZone": "UTC"},
					"end":            map[string]any{"dateTime": "2026-12-22T09:30:00.0000000", "timeZone": "UTC"},
					"organizer":      map[string]any{"emailAddress": map[string]any{"name": "Ana", "address": "ana@example.com"}},
					"location":       map[string]any{"displayName": "Room 1"},
					"onlineMeeting":  map[string]any{"joinUrl": "https://teams.example/join"},
					"isAllDay":       false,
					"showAs":         "busy",
					"responseStatus": map[string]any{"response": "accepted"},
					"bodyPreview":    "<p>Agenda <b>item</b></p>",
				},
			},
			"@odata.nextLink": m.base + "/graph/me/calendarView?page=2&startDateTime=x&endDateTime=y",
		})
	})
	m.setHandler(handler)
	cfg := testConfig(m)
	cfg.DataDir = t.TempDir()
	sleeps := 0
	cfg.Sleep = func(time.Duration) { sleeps++ }
	seedToken(t, cfg, TokenDocument{RefreshToken: "refresh-0", ClientID: DefaultClientID})
	client := NewClient(cfg)
	from := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	events, err := client.Calendar(context.Background(), CalendarOptions{From: from, Until: from.AddDate(0, 0, 7), Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0].Subject != "Standup" || events[1].ID != "e2" {
		t.Fatalf("unexpected events: %+v", events)
	}
	if !events[0].Online || events[0].JoinURL != "https://teams.example/join" || events[0].Organizer.Name != "Ana" || events[0].Location != "Room 1" || events[0].BodyPreview != "Agenda item" {
		t.Fatalf("event fields missing: %+v", events[0])
	}
	if sleeps == 0 {
		t.Fatal("expected a retry sleep on 429")
	}
	withBody, err := client.Calendar(context.Background(), CalendarOptions{From: from, Until: from.AddDate(0, 0, 1), IncludeBody: true})
	if err != nil || len(withBody) != 1 || withBody[0].Body != "Full agenda" {
		t.Fatalf("include body events = %+v err=%v", withBody, err)
	}
}
