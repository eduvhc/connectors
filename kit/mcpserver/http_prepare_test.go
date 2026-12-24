package mcpserver_test

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eduvhc/connectors/kit/mcpserver"
)

func TestPrepareReadsTheTokenOnce(t *testing.T) {
	server := newTestServer(t, mcpserver.Options{})
	path := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(path, []byte("file-token-for-tests\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_MCP_TOKEN", "")
	t.Setenv("TEST_MCP_TOKEN_FILE", path)
	address := freeAddress(t)
	prepared, err := server.Prepare(mcpserver.HTTPOptions{Addr: address, TokenEnv: "TEST_MCP_TOKEN", TokenFileEnv: "TEST_MCP_TOKEN_FILE"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- prepared.Serve(ctx) }()
	if status := waitForStatus(t, "http://"+address+"/mcp", "file-token-for-tests"); status == http.StatusUnauthorized {
		t.Fatalf("the prepared server lost its token: status %d", status)
	}
	cancel()
	if err := <-served; err != nil {
		t.Fatalf("serve: %v", err)
	}
}

func TestPrepareRefusesBadTokensAndAddresses(t *testing.T) {
	server := newTestServer(t, mcpserver.Options{})
	t.Setenv("TEST_MCP_TOKEN", "")
	if _, err := server.Prepare(mcpserver.HTTPOptions{TokenEnv: "TEST_MCP_TOKEN"}); err == nil {
		t.Fatal("expected a missing token error")
	}
	t.Setenv("TEST_MCP_TOKEN", "secret-token-for-tests")
	if _, err := server.Prepare(mcpserver.HTTPOptions{Addr: "0.0.0.0:0", TokenEnv: "TEST_MCP_TOKEN"}); err == nil || !strings.Contains(err.Error(), "loopback") {
		t.Fatalf("expected a loopback error, got %v", err)
	}
	if _, err := server.Prepare(mcpserver.HTTPOptions{Addr: "0.0.0.0:0", TokenEnv: "TEST_MCP_TOKEN", AllowNonLoopback: true}); err != nil {
		t.Fatalf("an allowed address was refused: %v", err)
	}
}

func freeAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	_ = listener.Close()
	return address
}

func waitForStatus(t *testing.T, url, token string) int {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		request, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(`{}`))
		request.Header.Set("Authorization", "Bearer "+token)
		request.Header.Set("Content-Type", "application/json")
		if response, err := http.DefaultClient.Do(request); err == nil {
			_ = response.Body.Close()
			return response.StatusCode
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the server never answered")
	return 0
}
