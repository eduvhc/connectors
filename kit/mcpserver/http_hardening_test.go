package mcpserver_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/eduvhc/connectors/kit/mcpserver"
)

const longToken = "0123456789abcdef-token"

func TestServeHTTPRefusesNonLoopbackUnlessAllowed(t *testing.T) {
	t.Setenv("HARDEN_TOKEN", longToken)
	server := newTestServer(t, mcpserver.Options{})
	for _, address := range []string{"0.0.0.0:0", "192.0.2.1:0", "example.com:0"} {
		err := server.ServeHTTP(context.Background(), mcpserver.HTTPOptions{Addr: address, TokenEnv: "HARDEN_TOKEN"})
		if err == nil || !strings.Contains(err.Error(), "loopback") {
			t.Fatalf("%s: err = %v", address, err)
		}
	}
}

func TestServeHTTPRefusesShortToken(t *testing.T) {
	t.Setenv("HARDEN_TOKEN", "short")
	server := newTestServer(t, mcpserver.Options{})
	err := server.ServeHTTP(context.Background(), mcpserver.HTTPOptions{Addr: "127.0.0.1:0", TokenEnv: "HARDEN_TOKEN"})
	if err == nil || !strings.Contains(err.Error(), "shorter") {
		t.Fatalf("err = %v", err)
	}
}

func TestServeHTTPStartsOnLoopbackAndStops(t *testing.T) {
	t.Setenv("HARDEN_TOKEN", longToken)
	server := newTestServer(t, mcpserver.Options{})
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if err := server.ServeHTTP(ctx, mcpserver.HTTPOptions{Addr: "127.0.0.1:0", TokenEnv: "HARDEN_TOKEN"}); err != nil {
		t.Fatal(err)
	}
}

func TestHTTPRejectsCrossOriginBrowserRequests(t *testing.T) {
	t.Setenv("HARDEN_TOKEN", longToken)
	handler, err := newTestServer(t, mcpserver.Options{}).HTTPHandler(mcpserver.HTTPOptions{TokenEnv: "HARDEN_TOKEN"})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader("{}"))
	request.Header.Set("Authorization", "Bearer "+longToken)
	request.Header.Set("Origin", "http://evil.example")
	request.Header.Set("Sec-Fetch-Site", "cross-site")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestWorldReadableTokenFileWarns(t *testing.T) {
	path := t.TempDir() + "/token"
	if err := os.WriteFile(path, []byte(longToken), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HARDEN_TOKEN", "")
	t.Setenv("HARDEN_TOKEN_FILE", path)
	var logs bytes.Buffer
	server := newTestServer(t, mcpserver.Options{Logger: slog.New(slog.NewTextHandler(&logs, nil))})
	if _, err := server.HTTPHandler(mcpserver.HTTPOptions{TokenEnv: "HARDEN_TOKEN", TokenFileEnv: "HARDEN_TOKEN_FILE"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), "readable by group or others") {
		t.Fatalf("no warning: %q", logs.String())
	}
}
