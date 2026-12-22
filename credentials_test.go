package teams

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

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
