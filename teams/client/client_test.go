package client

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eduvhc/connectors/kit/text"
)

func TestAuthStatus(t *testing.T) {
	m := newTestMicrosoft(t)
	cfg := testConfig(m)
	cfg.DataDir = t.TempDir()
	seedToken(t, cfg, TokenDocument{RefreshToken: "refresh-0", User: "me@example.com", ClientID: DefaultClientID})
	client := NewClient(cfg)
	status := client.AuthStatus(context.Background())
	if !status.SignedIn || status.User != "me@example.com" || !status.AuthzOK || status.Region != "emea" || !status.RenewsAutomatically || status.NeedsLogin {
		t.Fatalf("unexpected status: %+v", status)
	}
	for _, audience := range status.Audiences {
		if !audience.OK {
			t.Fatalf("audience failed: %+v", audience)
		}
	}
	encoded, _ := json.Marshal(status)
	if strings.Contains(string(encoded), "token") {
		t.Fatalf("status leaked token material: %s", encoded)
	}
	if m.authzCalls.Load() != 1 || m.tokenCalls.Load() != 2 {
		t.Fatalf("first status calls: authz=%d token=%d", m.authzCalls.Load(), m.tokenCalls.Load())
	}
	status = client.AuthStatus(context.Background())
	if !status.AuthzOK || !status.RenewsAutomatically {
		t.Fatalf("cached status failed: %+v", status)
	}
	if m.authzCalls.Load() != 1 || m.tokenCalls.Load() != 2 {
		t.Fatalf("cached status should make no network calls: authz=%d token=%d", m.authzCalls.Load(), m.tokenCalls.Load())
	}
}

func TestConversationsAndChatsPagination(t *testing.T) {
	m := newTestMicrosoft(t)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/chat/v1/users/ME/conversations" {
			if r.Header.Get("Authentication") != "skypetoken=skype-token" {
				http.Error(w, "bad skype token", http.StatusUnauthorized)
				return
			}
			if r.Header.Get("x-ms-client-version") != DefaultClientVersion {
				http.Error(w, "missing client version", http.StatusBadRequest)
				return
			}
			if r.URL.Query().Get("syncState") == "older" {
				writeTestJSON(w, map[string]any{
					"conversations": []map[string]any{
						{"id": "19:b@unq.gbl.spaces", "type": "Conversation", "threadProperties": map[string]any{"topic": "Second chat"}},
					},
					"_metadata": map[string]any{},
				})
				return
			}
			writeTestJSON(w, map[string]any{
				"conversations": []map[string]any{
					{
						"id":               "19:c@thread.tacv2",
						"type":             "Conversation",
						"threadProperties": map[string]any{"spaceThreadTopic": "Channel topic"},
					},
					{
						"id":               "19:a@unq.gbl.spaces",
						"type":             "Conversation",
						"threadProperties": map[string]any{"topic": "First chat", "threadType": "chat"},
						"memberProperties": []map[string]any{{"displayName": "Bo"}, {"displayName": "Ana"}},
						"lastMessage":      map[string]any{"id": "m1", "content": "<p>hello <b>there</b></p>", "from": "8:orgid:ana", "imdisplayname": "Ana", "originalarrivaltime": 1766400000000.0, "messagetype": "RichText/Html"},
					},
				},
				"_metadata": map[string]any{
					"backwardLink": m.base + "/chat/v1/users/ME/conversations?view=msnp24Equivalent&pageSize=200&syncState=older",
				},
			})
			return
		}
		http.NotFound(w, r)
	})
	m.setHandler(handler)
	cfg := testConfig(m)
	cfg.DataDir = t.TempDir()
	seedToken(t, cfg, TokenDocument{RefreshToken: "refresh-0", ClientID: DefaultClientID})
	client := NewClient(cfg)
	chats, err := client.Chats(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(chats) != 2 || chats[0].ID != "19:a@unq.gbl.spaces" || chats[1].ID != "19:b@unq.gbl.spaces" {
		t.Fatalf("unexpected chats: %+v", chats)
	}
	if chats[0].Topic != "First chat" || len(chats[0].Members) != 2 || chats[0].Members[0] != "Ana" {
		t.Fatalf("conversation fields missing: %+v", chats[0])
	}
	if chats[0].LastMessage == nil || chats[0].LastMessage.Text != "hello there" || chats[0].LastMessage.SenderName != "Ana" {
		t.Fatalf("last message preview: %+v", chats[0].LastMessage)
	}
	conversations, err := client.Conversations(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(conversations) != 1 || conversations[0].Kind != "channel" {
		t.Fatalf("unexpected conversations: %+v", conversations)
	}
}

func TestMessagesPaginationThreadAndFields(t *testing.T) {
	m := newTestMicrosoft(t)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conversation := "19:a@unq.gbl.spaces;messageid=root"
		if !strings.Contains(r.URL.Path, conversation) {
			http.Error(w, "unexpected path "+r.URL.Path, http.StatusNotFound)
			return
		}
		if r.URL.Query().Get("syncState") == "older" {
			writeTestJSON(w, map[string]any{
				"messages": []map[string]any{
					{"id": "m1", "content": "oldest", "from": "8:orgid:b", "imdisplayname": "Bo", "originalarrivaltime": "2026-12-22T10:00:00Z", "messagetype": "Text"},
				},
				"_metadata": map[string]any{},
			})
			return
		}
		writeTestJSON(w, map[string]any{
			"messages": []map[string]any{
				{"id": "m3", "content": "<p>newest <b>one</b></p>", "from": map[string]any{"mri": "8:orgid:a", "displayName": "Ana"}, "originalarrivaltime": 1766400300000.0, "messagetype": "RichText/Html", "sequenceId": 3},
				{"id": "m2", "content": "middle", "from": "8:orgid:c", "imdisplayname": "Cid", "composetime": "2026-12-22T10:01:00Z", "messagetype": "Text", "sequenceId": 2, "replyCount": 4},
			},
			"_metadata": map[string]any{
				"backwardLink": m.base + "/chat/v1/users/ME/conversations/19%3Aa%40unq.gbl.spaces%3Bmessageid%3Droot/messages?syncState=older",
			},
		})
	})
	m.setHandler(handler)
	cfg := testConfig(m)
	cfg.DataDir = t.TempDir()
	seedToken(t, cfg, TokenDocument{RefreshToken: "refresh-0", ClientID: DefaultClientID})
	client := NewClient(cfg)
	messages, err := client.Messages(context.Background(), "19:a@unq.gbl.spaces", MessageOptions{Limit: 3, ThreadRoot: "root"})
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 3 || messages[0].ID != "m1" || messages[1].ID != "m2" || messages[2].ID != "m3" {
		t.Fatalf("messages not chronological: %+v", messages)
	}
	if messages[2].Text != "newest one" || messages[2].Sender != "8:orgid:a" || messages[2].SenderName != "Ana" {
		t.Fatalf("message conversion failed: %+v", messages[2])
	}
	if messages[1].SenderName != "Cid" || messages[1].Time == "" || messages[1].SequenceID != "2" || messages[1].ReplyCount != 4 {
		t.Fatalf("message fallbacks failed: %+v", messages[1])
	}
}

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

func TestSkypeSessionCacheAvoidsCallsAndRefreshesOnExpiry(t *testing.T) {
	m := newTestMicrosoft(t)
	m.setHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/conversations") {
			writeTestJSON(w, map[string]any{"conversations": []map[string]any{}})
			return
		}
		http.NotFound(w, r)
	}))
	cfg := testConfig(m)
	cfg.DataDir = t.TempDir()
	seedToken(t, cfg, TokenDocument{RefreshToken: "refresh-0", ClientID: DefaultClientID})
	if _, err := NewClient(cfg).Chats(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	if m.tokenCalls.Load() != 1 || m.authzCalls.Load() != 1 {
		t.Fatalf("first command calls: token=%d authz=%d", m.tokenCalls.Load(), m.authzCalls.Load())
	}
	if _, err := NewClient(cfg).Chats(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	if m.tokenCalls.Load() != 1 || m.authzCalls.Load() != 1 {
		t.Fatalf("cached command should not refresh: token=%d authz=%d", m.tokenCalls.Load(), m.authzCalls.Load())
	}
	doc := NewSession(cfg).loadToken()
	if doc.SkypeSession == nil || doc.SkypeSession.SkypeToken != "skype-token" || doc.SkypeSession.ChatBase != m.base+"/chat" {
		t.Fatalf("skype session not cached: %+v", doc.SkypeSession)
	}
	if doc.RefreshToken != "refresh-1" {
		t.Fatalf("refresh token not persisted: %q", doc.RefreshToken)
	}
	cfg.Now = func() time.Time { return time.Unix(5000, 0) }
	if _, err := NewClient(cfg).Chats(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	if m.tokenCalls.Load() != 2 || m.authzCalls.Load() != 2 {
		t.Fatalf("expired cache should refresh once: token=%d authz=%d", m.tokenCalls.Load(), m.authzCalls.Load())
	}
	doc = NewSession(cfg).loadToken()
	if doc.RefreshToken != "refresh-2" {
		t.Fatalf("rotated refresh token not persisted after second refresh: %q", doc.RefreshToken)
	}
}

func TestDefaultClientLooksLikeWindowsTeams(t *testing.T) {
	cfg := DefaultConfig()
	for _, part := range []string{"Windows NT 10.0; Win64; x64", "Edg/159", "Teams/26213"} {
		if !strings.Contains(cfg.Identity.UserAgent, part) {
			t.Fatalf("default user agent missing %q: %q", part, cfg.Identity.UserAgent)
		}
	}
	if DefaultClientVersion == "" {
		t.Fatal("missing Teams client version")
	}
}

func TestHtmlToTextAndParseWhenSmoke(t *testing.T) {
	cases := map[string]string{
		"<p>Hello <b>world</b></p><p>Next<br/>line</p>": "Hello world\nNext\nline",
		"":                 "",
		"plain &amp; text": "plain & text",
		`<blockquote itemscope="" itemtype="http://schema.skype.com/Reply" itemid="1"><strong itemprop="mri">Ana</strong><span itemprop="time">1</span><p itemprop="preview">Bom dia</p></blockquote><p>ficou bem</p>`: "ficou bem",
	}
	for input, expected := range cases {
		if got := text.FromHTML(input); got != expected {
			t.Fatalf("FromHTML(%q) = %q, want %q", input, got, expected)
		}
	}
}
