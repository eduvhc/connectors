package mcpserver_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/eduvhc/connectors/kit/mcpserver"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type echoInput struct {
	Limit int    `json:"limit" jsonschema:"maximum number of results"`
	Name  string `json:"name,omitempty"`
}

type echoOutput struct {
	Limit     int    `json:"limit"`
	Name      string `json:"name,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
}

func newTestServer(t *testing.T, options mcpserver.Options) *mcpserver.Server {
	t.Helper()
	if options.Name == "" {
		options.Name = "test-tool"
	}
	if options.Version == "" {
		options.Version = "1.2.3"
	}
	server := mcpserver.New(options)
	mcpserver.AddTool(server, mcpserver.ToolSpec{
		Name:        "echo",
		Description: "Echo a name and a bounded limit.",
		Source:      "tool echo",
	}, func(_ context.Context, input echoInput) (echoOutput, error) {
		return echoOutput{Limit: input.Limit, Name: input.Name}, nil
	})
	return server
}

type bearerTransport struct {
	token string
}

func (t bearerTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	if t.token != "" {
		clone.Header.Set("Authorization", "Bearer "+t.token)
	}
	return http.DefaultTransport.RoundTrip(clone)
}

func connectHTTP(t *testing.T, server *mcpserver.Server, token string) *mcp.ClientSession {
	t.Helper()
	t.Setenv("TEST_MCP_TOKEN", "secret-token-for-tests")
	handler, err := server.HTTPHandler(mcpserver.HTTPOptions{TokenEnv: "TEST_MCP_TOKEN"})
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(handler)
	t.Cleanup(httpServer.Close)
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1"}, nil)
	httpClient := &http.Client{Transport: bearerTransport{token: token}}
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:             httpServer.URL + "/mcp",
		HTTPClient:           httpClient,
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func toolText(result *mcp.CallToolResult) string {
	var parts []string
	for _, content := range result.Content {
		if text, ok := content.(*mcp.TextContent); ok {
			parts = append(parts, text.Text)
		}
	}
	return strings.Join(parts, "\n")
}
