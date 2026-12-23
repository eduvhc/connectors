package client

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"
)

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
