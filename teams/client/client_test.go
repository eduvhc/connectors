package client

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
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
