package mcpserver_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/eduvhc/connectors/kit/mcpserver"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestHTTPBearerTokenAndHealth(t *testing.T) {
	server := newTestServer(t, mcpserver.Options{})
	t.Setenv("TEST_MCP_TOKEN", "")
	t.Setenv("TEST_MCP_TOKEN_FILE", "")
	if _, err := server.HTTPHandler(mcpserver.HTTPOptions{TokenEnv: "TEST_MCP_TOKEN", TokenFileEnv: "TEST_MCP_TOKEN_FILE"}); err == nil {
		t.Fatal("expected missing token error")
	}

	t.Setenv("TEST_MCP_TOKEN", "secret-token-for-tests")
	handler, err := server.HTTPHandler(mcpserver.HTTPOptions{TokenEnv: "TEST_MCP_TOKEN"})
	if err != nil {
		t.Fatal(err)
	}
	testServer := httptest.NewServer(handler)
	defer testServer.Close()

	response, err := http.Get(testServer.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d", response.StatusCode)
	}

	for _, authorization := range []string{"", "Bearer wrong-token"} {
		request, _ := http.NewRequest(http.MethodPost, testServer.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Accept", "application/json, text/event-stream")
		if authorization != "" {
			request.Header.Set("Authorization", authorization)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusUnauthorized {
			t.Fatalf("authorization %q status = %d", authorization, response.StatusCode)
		}
	}

	path := t.TempDir() + "/token"
	if err := os.WriteFile(path, []byte("file-token-for-tests\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_MCP_TOKEN", "")
	t.Setenv("TEST_MCP_TOKEN_FILE", path)
	if _, err := server.HTTPHandler(mcpserver.HTTPOptions{TokenEnv: "TEST_MCP_TOKEN", TokenFileEnv: "TEST_MCP_TOKEN_FILE"}); err != nil {
		t.Fatalf("token file: %v", err)
	}
}

func TestHTTPTokenFromFileAuthorizes(t *testing.T) {
	server := newTestServer(t, mcpserver.Options{})
	path := t.TempDir() + "/token"
	if err := os.WriteFile(path, []byte("file-token-for-tests\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_MCP_TOKEN", "")
	t.Setenv("TEST_MCP_TOKEN_FILE", path)
	handler, err := server.HTTPHandler(mcpserver.HTTPOptions{TokenEnv: "TEST_MCP_TOKEN", TokenFileEnv: "TEST_MCP_TOKEN_FILE"})
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:             httpServer.URL + "/mcp",
		HTTPClient:           &http.Client{Transport: bearerTransport{token: "file-token-for-tests"}},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if _, err := session.ListTools(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
}
