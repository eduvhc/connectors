package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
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
	refreshes  []string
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
			m.methods.Lock()
			m.refreshes = append(m.refreshes, r.Form.Get("refresh_token"))
			m.methods.Unlock()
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

func tokenOf(s *Session) TokenDocument {
	doc, err := s.loadToken(context.Background())
	if err != nil {
		panic(err)
	}
	return doc
}
