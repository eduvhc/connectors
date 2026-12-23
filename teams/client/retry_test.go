package client

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func graphClient(t *testing.T, m *testMicrosoft) *Client {
	t.Helper()
	cfg := testConfig(m)
	cfg.DataDir = t.TempDir()
	seedToken(t, cfg, TokenDocument{RefreshToken: "refresh-0", ClientID: DefaultClientID})
	return NewClient(cfg)
}

func TestCancelledContextIsNotRetried(t *testing.T) {
	m := newTestMicrosoft(t)
	ctx, cancel := context.WithCancel(context.Background())
	var calls atomic.Int32
	m.setHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		cancel()
		http.Error(w, "busy", http.StatusServiceUnavailable)
	}))
	_, err := graphClient(t, m).Teams(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1", calls.Load())
	}
}

func TestRetrySleepStopsWhenContextEnds(t *testing.T) {
	m := newTestMicrosoft(t)
	m.setHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "30")
		http.Error(w, "busy", http.StatusTooManyRequests)
	}))
	cfg := testConfig(m)
	cfg.Sleep = nil
	cfg.DataDir = t.TempDir()
	seedToken(t, cfg, TokenDocument{RefreshToken: "refresh-0", ClientID: DefaultClientID})
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	started := time.Now()
	_, err := NewClient(cfg).Teams(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want deadline exceeded, got %v", err)
	}
	if time.Since(started) > 5*time.Second {
		t.Fatal("retry sleep ignored the context")
	}
}

func TestUnauthorizedDropsAudienceTokenAndRetriesOnce(t *testing.T) {
	m := newTestMicrosoft(t)
	var calls atomic.Int32
	m.setHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			http.Error(w, "expired", http.StatusUnauthorized)
			return
		}
		writeTestJSON(w, map[string]any{"value": []map[string]any{{"id": "t1", "displayName": "T"}}})
	}))
	teams, err := graphClient(t, m).Teams(context.Background())
	if err != nil || len(teams) != 1 {
		t.Fatalf("teams = %v, err = %v", teams, err)
	}
	if m.tokenCalls.Load() != 2 {
		t.Fatalf("token calls = %d, want 2", m.tokenCalls.Load())
	}
}

func TestUnauthorizedTwiceFails(t *testing.T) {
	m := newTestMicrosoft(t)
	var calls atomic.Int32
	m.setHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Error(w, "no", http.StatusUnauthorized)
	}))
	if _, err := graphClient(t, m).Teams(context.Background()); err == nil {
		t.Fatal("expected error")
	}
	if calls.Load() != 2 {
		t.Fatalf("calls = %d, want 2", calls.Load())
	}
}

func TestUnauthorizedChatDropsSkypeSession(t *testing.T) {
	m := newTestMicrosoft(t)
	var calls atomic.Int32
	m.setHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			http.Error(w, "expired", http.StatusUnauthorized)
			return
		}
		writeTestJSON(w, map[string]any{"conversations": []map[string]any{}})
	}))
	if _, err := graphClient(t, m).Chats(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	if m.authzCalls.Load() != 2 {
		t.Fatalf("authz calls = %d, want 2", m.authzCalls.Load())
	}
}

func TestOversizedResponseIsAnError(t *testing.T) {
	m := newTestMicrosoft(t)
	m.setHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"value":[` + strings.Repeat(" ", 200) + `]}`))
	}))
	cfg := testConfig(m)
	cfg.MaxResponseBytes = 100
	cfg.DataDir = t.TempDir()
	seedToken(t, cfg, TokenDocument{RefreshToken: "refresh-0", ClientID: DefaultClientID})
	_, err := NewClient(cfg).Teams(context.Background())
	if err == nil || !strings.Contains(err.Error(), "response too large") {
		t.Fatalf("err = %v", err)
	}
}
