package teams

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type testMicrosoft struct {
	server     *httptest.Server
	base       string
	tokenCalls atomic.Int32
	authzCalls atomic.Int32
	methods    sync.Mutex
	seen       []string
	headers    []http.Header
	handler    http.Handler
}

func (m *testMicrosoft) setHandler(handler http.Handler) {
	m.methods.Lock()
	m.handler = handler
	m.methods.Unlock()
}

func newTestMicrosoft(t *testing.T) *testMicrosoft {
	t.Helper()
	m := &testMicrosoft{}
	m.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.methods.Lock()
		m.seen = append(m.seen, r.Method+" "+r.URL.Path)
		m.headers = append(m.headers, r.Header.Clone())
		handler := m.handler
		m.methods.Unlock()
		if r.URL.Path != "/token" && r.URL.Path != "/authz" {
			if handler != nil {
				handler.ServeHTTP(w, r)
				return
			}
			http.NotFound(w, r)
			return
		}
		switch {
		case r.URL.Path == "/token":
			m.tokenCalls.Add(1)
			r.ParseForm()
			if r.Form.Get("grant_type") != "refresh_token" {
				http.Error(w, "bad grant", http.StatusBadRequest)
				return
			}
			scope := r.Form.Get("scope")
			access := "token"
			switch {
			case strings.Contains(scope, "api.spaces.skype.com"):
				access = "spaces-token"
			case strings.Contains(scope, "graph.microsoft.com"):
				access = "graph-token"
			case strings.Contains(scope, "chatsvcagg.teams.microsoft.com"):
				access = "csagg-token"
			}
			writeTestJSON(w, map[string]any{
				"access_token":  access,
				"refresh_token": fmt.Sprintf("refresh-%d", m.tokenCalls.Load()),
				"expires_in":    3600,
				"scope":         scope,
			})
		case r.URL.Path == "/authz":
			m.authzCalls.Add(1)
			if r.Header.Get("Authorization") != "Bearer spaces-token" {
				http.Error(w, "bad authz token", http.StatusUnauthorized)
				return
			}
			writeTestJSON(w, map[string]any{
				"tokens": map[string]any{"skypeToken": "skype-token", "expiresIn": 3600},
				"region": "emea",
				"regionGtms": map[string]any{
					"chatService": m.base + "/chat",
					"middleTier":  m.base + "/mt",
				},
			})
		}
	}))
	m.base = m.server.URL
	t.Cleanup(m.server.Close)
	return m
}

func writeTestJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(value)
}

func seedToken(t *testing.T, cfg Config, doc TokenDocument) {
	t.Helper()
	session := NewSession(cfg)
	if err := session.saveToken(doc); err != nil {
		t.Fatal(err)
	}
}

func testConfig(m *testMicrosoft) Config {
	return Config{
		DataDir:   "/tmp/unused",
		ClientID:  DefaultClientID,
		TokenURL:  m.base + "/token",
		AuthzURL:  m.base + "/authz",
		GraphBase: m.base + "/graph",
		TimeZone:  "UTC",
		Now:       func() time.Time { return time.Unix(1000, 0) },
		Sleep:     func(time.Duration) {},
	}
}

func TestTokenMintCacheRotation(t *testing.T) {
	m := newTestMicrosoft(t)
	cfg := testConfig(m)
	cfg.DataDir = t.TempDir()
	seedToken(t, cfg, TokenDocument{
		RefreshToken: "refresh-0",
		User:         "me@example.com",
		Obtained:     "2026-12-15T22:09:00Z",
		ClientID:     DefaultClientID,
	})
	client := NewClient(cfg)
	session := client.Session()
	token, err := session.accessToken(context.Background(), AudienceSpaces)
	if err != nil || token != "spaces-token" {
		t.Fatalf("spaces token: %q %v", token, err)
	}
	token, err = session.accessToken(context.Background(), AudienceGraph)
	if err != nil || token != "graph-token" {
		t.Fatalf("graph token: %q %v", token, err)
	}
	if m.tokenCalls.Load() != 2 {
		t.Fatalf("expected 2 token calls, got %d", m.tokenCalls.Load())
	}
	if _, err := session.accessToken(context.Background(), AudienceGraph); err != nil {
		t.Fatal(err)
	}
	if m.tokenCalls.Load() != 2 {
		t.Fatalf("cached token should not refresh, got %d calls", m.tokenCalls.Load())
	}
	doc := session.loadToken()
	if doc.RefreshToken != "refresh-2" {
		t.Fatalf("refresh token not rotated: %q", doc.RefreshToken)
	}
	if doc.RefreshToken != "refresh-2" || doc.User != "me@example.com" || doc.Obtained != "2026-12-15T22:09:00Z" {
		t.Fatalf("token metadata lost: %+v", doc)
	}
	if doc.AudienceTokens[AudienceSpaces].AccessToken != "spaces-token" || doc.AudienceTokens[AudienceGraph].AccessToken != "graph-token" {
		t.Fatalf("audience cache missing: %+v", doc.AudienceTokens)
	}
	info, _ := os.Stat(filepath.Join(cfg.DataDir, "token.json"))
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("token file mode: %o", info.Mode().Perm())
	}
}

func TestCredentialsSeedAndKeepRotatedState(t *testing.T) {
	m := newTestMicrosoft(t)
	cfg := testConfig(m)
	cfg.DataDir = t.TempDir()
	cfg.Credentials = `{"refresh_token":"seed-rt","user":"seed@example.com","client_id":"` + DefaultClientID + `"}`
	if got := NewSession(cfg).loadToken(); got.RefreshToken != "seed-rt" {
		t.Fatalf("seed not loaded: %+v", got)
	}
	if info, err := os.Stat(filepath.Join(cfg.DataDir, "token.json")); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("seed not written eagerly: %v %v", info, err)
	}
	cfg.Credentials = `{"refresh_token":"other-rt"}`
	seedToken(t, cfg, TokenDocument{RefreshToken: "seed-rt", User: "seed@example.com", ClientID: DefaultClientID})
	client := NewClient(cfg)
	status := client.AuthStatus(context.Background())
	if !status.SignedIn || !status.AuthzOK || status.User != "seed@example.com" {
		t.Fatalf("seeded status failed: %+v", status)
	}
	info, err := os.Stat(filepath.Join(cfg.DataDir, "token.json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("seeded token file: %v %v", info, err)
	}
	doc := client.Session().loadToken()
	if doc.RefreshToken == "seed-rt" || doc.RefreshToken == "" {
		t.Fatalf("rotated refresh token not stored: %+v", doc)
	}
	cfg.Credentials = `{"refresh_token":"other-rt"}`
	if got := NewSession(cfg).loadToken().RefreshToken; got != doc.RefreshToken {
		t.Fatalf("state should win over seed: %q", got)
	}
}

func TestCredentialsPathSeedsRawToken(t *testing.T) {
	m := newTestMicrosoft(t)
	cfg := testConfig(m)
	cfg.DataDir = t.TempDir()
	path := filepath.Join(t.TempDir(), "credentials")
	if err := os.WriteFile(path, []byte("raw-refresh-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg.Credentials = path
	client := NewClient(cfg)
	if _, err := client.Session().accessToken(context.Background(), AudienceSpaces); err != nil {
		t.Fatal(err)
	}
	doc := client.Session().loadToken()
	if doc.RefreshToken != "refresh-1" || doc.ClientID != DefaultClientID {
		t.Fatalf("raw seed did not refresh: %+v", doc)
	}
	cfg2 := testConfig(m)
	cfg2.DataDir = t.TempDir()
	cfg2.Credentials = path
	if got := NewSession(cfg2).loadToken().RefreshToken; got != "raw-refresh-token" {
		t.Fatalf("path-shaped seed not read: %q", got)
	}
}

func TestTokenRefreshConcurrentCallsRefreshOnce(t *testing.T) {
	m := newTestMicrosoft(t)
	cfg := testConfig(m)
	cfg.DataDir = t.TempDir()
	seedToken(t, cfg, TokenDocument{RefreshToken: "refresh-0", ClientID: DefaultClientID})
	client := NewClient(cfg)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := client.Session().accessToken(context.Background(), AudienceSpaces); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	if m.tokenCalls.Load() != 1 {
		t.Fatalf("expected one refresh under lock, got %d", m.tokenCalls.Load())
	}
}

func TestInvalidGrantIsAuthErrorAndKeepsRefreshToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		writeTestJSON(w, map[string]any{
			"error":             "invalid_grant",
			"error_description": "interaction required",
		})
	}))
	defer server.Close()
	cfg := Config{
		DataDir:   t.TempDir(),
		TokenURL:  server.URL,
		AuthzURL:  server.URL,
		GraphBase: server.URL,
		TimeZone:  "UTC",
		Now:       func() time.Time { return time.Unix(1000, 0) },
	}
	seedToken(t, cfg, TokenDocument{RefreshToken: "refresh-0", ClientID: DefaultClientID})
	client := NewClient(cfg)
	_, err := client.Session().accessToken(context.Background(), AudienceGraph)
	authErr, ok := err.(*AuthError)
	if !ok || !authErr.Permanent {
		t.Fatalf("expected permanent auth error, got %#v", err)
	}
	if strings.Contains(err.Error(), "interaction required") == false {
		t.Fatalf("expected description in auth error: %s", err.Error())
	}
	apiErr := newAPIError(400, []byte(`{"error":"invalid_grant","access_token":"secret-token"}`))
	if strings.Contains(apiErr.Error(), "secret-token") {
		t.Fatalf("api error leaked body: %s", apiErr.Error())
	}
	doc := client.Session().loadToken()
	if doc.RefreshToken != "refresh-0" {
		t.Fatalf("refresh token must remain after refusal: %+v", doc)
	}
}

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
				{"id": "m2", "content": "middle", "from": "8:orgid:c", "imdisplayname": "Cid", "composetime": "2026-12-22T10:01:00Z", "messagetype": "Text", "sequenceId": 2},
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
	if messages[1].SenderName != "Cid" || messages[1].Time == "" || messages[1].SequenceID != "2" {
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
}

func TestReadOperationsOnlyUseGet(t *testing.T) {
	m := newTestMicrosoft(t)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("read operation used %s %s", r.Method, r.URL.Path)
			http.Error(w, "write not allowed", http.StatusMethodNotAllowed)
			return
		}
		switch {
		case strings.Contains(r.URL.Path, "/conversations") && strings.HasSuffix(r.URL.Path, "/messages"):
			writeTestJSON(w, map[string]any{"messages": []map[string]any{}})
		case strings.Contains(r.URL.Path, "/conversations"):
			writeTestJSON(w, map[string]any{"conversations": []map[string]any{}})
		case r.URL.Path == "/graph/me/joinedTeams":
			writeTestJSON(w, map[string]any{"value": []map[string]any{}})
		case r.URL.Path == "/graph/me/calendarView":
			writeTestJSON(w, map[string]any{"value": []map[string]any{}})
		default:
			http.NotFound(w, r)
		}
	})
	m.setHandler(handler)
	cfg := testConfig(m)
	cfg.DataDir = t.TempDir()
	seedToken(t, cfg, TokenDocument{RefreshToken: "refresh-0", ClientID: DefaultClientID})
	client := NewClient(cfg)
	if _, err := client.Chats(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Messages(context.Background(), "19:a@unq.gbl.spaces", MessageOptions{Limit: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Channels(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Calendar(context.Background(), CalendarOptions{}); err != nil {
		t.Fatal(err)
	}
	m.methods.Lock()
	defer m.methods.Unlock()
	if len(m.seen) == 0 {
		t.Fatal("no requests recorded")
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

func TestLoginDeviceCodePollsAndSavesToken(t *testing.T) {
	polls := atomic.Int32{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		switch r.URL.Path {
		case "/device":
			if r.Form.Get("client_id") == "" || !strings.Contains(r.Form.Get("scope"), "api.spaces.skype.com") {
				http.Error(w, "bad device form", http.StatusBadRequest)
				return
			}
			writeTestJSON(w, map[string]any{
				"device_code": "device", "user_code": "CODE", "verification_uri": "https://login.example/device",
				"message": "Open https://login.example/device and enter CODE", "expires_in": 30, "interval": 1,
			})
		case "/token":
			if r.Form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:device_code" {
				http.Error(w, "bad grant", http.StatusBadRequest)
				return
			}
			if polls.Add(1) == 1 {
				w.WriteHeader(http.StatusBadRequest)
				writeTestJSON(w, map[string]any{"error": "authorization_pending"})
				return
			}
			header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`))
			payload := base64.RawURLEncoding.EncodeToString([]byte(`{"preferred_username":"me@example.com"}`))
			writeTestJSON(w, map[string]any{
				"access_token": "token", "refresh_token": "refresh-login", "id_token": header + "." + payload + ".sig", "expires_in": 3600,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	cfg := Config{
		DataDir:   t.TempDir(),
		ClientID:  DefaultClientID,
		TokenURL:  server.URL + "/token",
		DeviceURL: server.URL + "/device",
		AuthzURL:  server.URL,
		GraphBase: server.URL,
		TimeZone:  "UTC",
		Now:       func() time.Time { return time.Unix(1000, 0) },
	}
	client := NewClient(cfg)
	var output bytes.Buffer
	if err := client.Session().Login(context.Background(), &output); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "Open https://login.example/device and enter CODE") || !strings.Contains(output.String(), "Signed in as me@example.com") {
		t.Fatalf("unexpected login output: %q", output.String())
	}
	doc := client.Session().loadToken()
	if doc.RefreshToken != "refresh-login" || doc.User != "me@example.com" || doc.ClientID != DefaultClientID || doc.Obtained == "" {
		t.Fatalf("unexpected saved login: %+v", doc)
	}
	if polls.Load() != 2 {
		t.Fatalf("expected two polls, got %d", polls.Load())
	}
	info, err := os.Stat(filepath.Join(cfg.DataDir, "token.json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("token file permissions: %v %v", info, err)
	}
}

func TestEveryRequestCarriesClientIdentity(t *testing.T) {
	m := newTestMicrosoft(t)
	m.setHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/conversations") && strings.HasSuffix(r.URL.Path, "/messages"):
			writeTestJSON(w, map[string]any{"messages": []map[string]any{}})
		case strings.Contains(r.URL.Path, "/conversations"):
			writeTestJSON(w, map[string]any{"conversations": []map[string]any{}})
		case r.URL.Path == "/graph/me/joinedTeams":
			writeTestJSON(w, map[string]any{"value": []map[string]any{}})
		case r.URL.Path == "/graph/me/calendarView":
			writeTestJSON(w, map[string]any{"value": []map[string]any{}})
		default:
			http.NotFound(w, r)
		}
	}))
	cfg := testConfig(m)
	cfg.DataDir = t.TempDir()
	cfg.Identity = ClientIdentity{UserAgent: "TestWindowsTeams/1", AcceptLanguage: "pt-PT,pt;q=0.9", ClientVersion: "999/1", SessionID: "session-fixed"}
	seedToken(t, cfg, TokenDocument{RefreshToken: "refresh-0", ClientID: DefaultClientID})
	client := NewClient(cfg)
	if _, err := client.Chats(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Messages(context.Background(), "19:a@unq.gbl.spaces", MessageOptions{Limit: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Channels(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Calendar(context.Background(), CalendarOptions{}); err != nil {
		t.Fatal(err)
	}
	m.methods.Lock()
	defer m.methods.Unlock()
	correlations := map[string]struct{}{}
	for _, seen := range m.seen {
		if !strings.HasPrefix(seen, "GET ") && !strings.HasPrefix(seen, "POST ") {
			t.Fatalf("unexpected captured method: %s", seen)
		}
	}
	if len(m.headers) == 0 {
		t.Fatal("no headers captured")
	}
	for index, headers := range m.headers {
		if headers.Get("User-Agent") != "TestWindowsTeams/1" || headers.Get("Accept-Language") != "pt-PT,pt;q=0.9" || headers.Get("Accept") != DefaultAccept {
			t.Fatalf("request %d identity mismatch: %v", index, headers)
		}
		if headers.Get("x-ms-session-id") != "session-fixed" {
			t.Fatalf("request %d session id mismatch: %q", index, headers.Get("x-ms-session-id"))
		}
		if headers.Get("x-ms-client-version") != "999/1" {
			t.Fatalf("request %d client version mismatch: %q", index, headers.Get("x-ms-client-version"))
		}
		if headers.Get("x-ms-correlation-id") == "" {
			t.Fatalf("request %d missing correlation id", index)
		}
		correlations[headers.Get("x-ms-correlation-id")] = struct{}{}
	}
	if len(correlations) < 2 {
		t.Fatal("correlation ids should vary per request")
	}
}

func TestRequestDebugLoggingRedactsCredentials(t *testing.T) {
	m := newTestMicrosoft(t)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/conversations") {
			writeTestJSON(w, map[string]any{"conversations": []map[string]any{}})
			return
		}
		http.NotFound(w, r)
	})
	m.setHandler(handler)
	cfg := testConfig(m)
	cfg.DataDir = t.TempDir()
	cfg.DebugHTTP = true
	var log bytes.Buffer
	cfg.Diagnostics = &log
	seedToken(t, cfg, TokenDocument{RefreshToken: "refresh-0", ClientID: DefaultClientID})
	if _, err := NewClient(cfg).Chats(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	output := log.String()
	for _, expected := range []string{"teams http POST", "teams http GET", "Authorization=<redacted>", "Authentication=<redacted>"} {
		if !strings.Contains(output, expected) {
			t.Fatalf("log missing %q:\n%s", expected, output)
		}
	}
	for _, forbidden := range []string{"spaces-token", "skype-token", "refresh-0"} {
		if strings.Contains(output, forbidden) {
			t.Fatalf("log leaked %q:\n%s", forbidden, output)
		}
	}
}

func TestDefaultConfigReadsTuningEnvironment(t *testing.T) {
	t.Setenv("TEAMS_REQUEST_DELAY", "250ms")
	t.Setenv("TEAMS_REQUEST_JITTER", "100ms")
	t.Setenv("TEAMS_DEBUG_HTTP", "true")
	cfg := DefaultConfig()
	if cfg.RequestDelay != 250*time.Millisecond || cfg.RequestJitter != 100*time.Millisecond || !cfg.DebugHTTP {
		t.Fatalf("tuning environment not read: delay=%v jitter=%v debug=%v", cfg.RequestDelay, cfg.RequestJitter, cfg.DebugHTTP)
	}
	session := NewSession(Config{DataDir: t.TempDir()})
	if session.cfg.RequestDelay != 250*time.Millisecond || session.cfg.RequestJitter != 100*time.Millisecond || !session.cfg.DebugHTTP {
		t.Fatalf("custom config did not inherit tuning: %+v", session.cfg)
	}
}

func TestMissingCredentialsPathIsNotARefreshToken(t *testing.T) {
	cfg := testConfig(newTestMicrosoft(t))
	cfg.DataDir = t.TempDir()
	cfg.Credentials = filepath.Join(t.TempDir(), "missing")
	if doc := NewSession(cfg).loadToken(); doc.RefreshToken != "" {
		t.Fatalf("missing credentials path treated as token: %+v", doc)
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
	}
	for input, expected := range cases {
		if got := htmlToText(input); got != expected {
			t.Fatalf("htmlToText(%q) = %q, want %q", input, got, expected)
		}
	}
}
