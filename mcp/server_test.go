package mcp_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	toolkitmcp "github.com/eduvhc/toolkit/mcp"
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

func newTestServer(t *testing.T, options toolkitmcp.Options) *toolkitmcp.Server {
	t.Helper()
	if options.Name == "" {
		options.Name = "test-tool"
	}
	if options.Version == "" {
		options.Version = "1.2.3"
	}
	server := toolkitmcp.New(options)
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{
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

func connectHTTP(t *testing.T, server *toolkitmcp.Server, token string) *mcp.ClientSession {
	t.Helper()
	t.Setenv("TEST_MCP_TOKEN", "secret-token")
	handler, err := server.HTTPHandler(toolkitmcp.HTTPOptions{TokenEnv: "TEST_MCP_TOKEN"})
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

func TestToolsAreReadOnlyAndTyped(t *testing.T) {
	server := newTestServer(t, toolkitmcp.Options{})
	session := connectHTTP(t, server, "secret-token")
	ctx := context.Background()
	listed, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.Tools) != 1 {
		t.Fatalf("tools = %d, want 1", len(listed.Tools))
	}
	tool := listed.Tools[0]
	if tool.Name != "echo" || tool.Description != "Echo a name and a bounded limit." {
		t.Fatalf("tool = %+v", tool)
	}
	if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint || tool.Annotations.OpenWorldHint == nil || !*tool.Annotations.OpenWorldHint {
		t.Fatalf("annotations = %+v", tool.Annotations)
	}
	schema, ok := tool.InputSchema.(map[string]any)
	if !ok {
		t.Fatalf("input schema type = %T", tool.InputSchema)
	}
	properties, _ := schema["properties"].(map[string]any)
	limitSchema, _ := properties["limit"].(map[string]any)
	if limitSchema["type"] != "integer" {
		t.Fatalf("limit schema = %#v", limitSchema)
	}
	if specs := server.Tools(); len(specs) != 1 || specs[0].Source != "tool echo" {
		t.Fatalf("registered specs = %+v", specs)
	}

	for _, test := range []struct {
		name      string
		arguments map[string]any
		wantLimit int
	}{
		{"integer", map[string]any{"limit": 10, "name": "a"}, 10},
		{"numeric string", map[string]any{"limit": "10", "name": "a"}, 10},
		{"base ten string", map[string]any{"limit": "10.0", "name": "a"}, 10},
		{"float", map[string]any{"limit": 7.6, "name": "a"}, 8},
	} {
		t.Run(test.name, func(t *testing.T) {
			result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "echo", Arguments: test.arguments})
			if err != nil {
				t.Fatal(err)
			}
			if result.IsError {
				t.Fatalf("tool error: %s", toolText(result))
			}
			var output echoOutput
			if err := json.Unmarshal([]byte(toolText(result)), &output); err != nil {
				t.Fatalf("output text %q: %v", toolText(result), err)
			}
			if output.Limit != test.wantLimit {
				t.Fatalf("limit = %d, want %d", output.Limit, test.wantLimit)
			}
		})
	}

	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "echo", Arguments: map[string]any{"limit": "not a number"}})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError || !strings.Contains(toolText(result), "limit") {
		t.Fatalf("invalid input result = isError %v text %q", result.IsError, toolText(result))
	}
}

func TestWriteToolAnnotations(t *testing.T) {
	server := toolkitmcp.New(toolkitmcp.Options{Name: "write", Version: "1"})
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{Name: "draft", Description: "Write a draft.", Write: true}, func(context.Context, struct{}) (struct{}, error) {
		return struct{}{}, nil
	})
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{Name: "trash", Description: "Move to trash.", Write: true, Destructive: true}, func(context.Context, struct{}) (struct{}, error) {
		return struct{}{}, nil
	})
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{Name: "read", Description: "Read.", Destructive: true}, func(context.Context, struct{}) (struct{}, error) {
		return struct{}{}, nil
	})
	session := connectHTTP(t, server, "secret-token")
	listed, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][2]bool{"draft": {false, false}, "trash": {false, true}, "read": {true, false}}
	for _, tool := range listed.Tools {
		got := [2]bool{tool.Annotations.ReadOnlyHint, tool.Annotations.DestructiveHint != nil && *tool.Annotations.DestructiveHint}
		if got != want[tool.Name] {
			t.Fatalf("%s readOnly, destructive = %v, want %v", tool.Name, got, want[tool.Name])
		}
	}
}

func TestErrorMappingResultLimitAndObserver(t *testing.T) {
	errSecret := errors.New("secret-detail")
	observed := make(chan toolkitmcp.ToolCall, 8)
	server := toolkitmcp.New(toolkitmcp.Options{
		Name:           "errors",
		Version:        "1",
		MaxResultBytes: 32,
		ErrorText: func(err error) string {
			if errors.Is(err, errSecret) {
				return "safe error"
			}
			return err.Error()
		},
		Observe: func(_ context.Context, call toolkitmcp.ToolCall) {
			observed <- call
		},
	})
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{Name: "fault", Description: "Return an expected fault."}, func(context.Context, struct{}) (struct{}, error) {
		return struct{}{}, toolkitmcp.Faultf("use a smaller range")
	})
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{Name: "mapped", Description: "Return a mapped domain error."}, func(context.Context, struct{}) (struct{}, error) {
		return struct{}{}, errSecret
	})
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{Name: "large", Description: "Return a large result."}, func(context.Context, struct{}) (map[string]string, error) {
		return map[string]string{"value": strings.Repeat("x", 100)}, nil
	})
	session := connectHTTP(t, server, "secret-token")
	ctx := context.Background()

	faultResult, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "fault"})
	if err != nil {
		t.Fatal(err)
	}
	if !faultResult.IsError || toolText(faultResult) != "use a smaller range" {
		t.Fatalf("fault result = %v %q", faultResult.IsError, toolText(faultResult))
	}
	mappedResult, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "mapped"})
	if err != nil {
		t.Fatal(err)
	}
	if !mappedResult.IsError || toolText(mappedResult) != "safe error" || strings.Contains(toolText(mappedResult), "secret") {
		t.Fatalf("mapped result = %v %q", mappedResult.IsError, toolText(mappedResult))
	}
	largeResult, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "large"})
	if err != nil {
		t.Fatal(err)
	}
	if !largeResult.IsError || !strings.Contains(toolText(largeResult), "limit") {
		t.Fatalf("large result = %v %q", largeResult.IsError, toolText(largeResult))
	}

	seen := map[string]toolkitmcp.ToolCall{}
	deadline := time.After(2 * time.Second)
	for len(seen) < 3 {
		select {
		case call := <-observed:
			seen[call.Name] = call
		case <-deadline:
			t.Fatalf("observed = %+v", seen)
		}
	}
	if seen["fault"].Failed != true || seen["mapped"].Failed != true || seen["large"].ResultBytes == 0 || !seen["large"].Failed {
		t.Fatalf("observed calls = %+v", seen)
	}
	for name, call := range seen {
		if call.Duration <= 0 {
			t.Fatalf("%s duration = %v", name, call.Duration)
		}
	}
}

func TestHTTPBearerTokenAndHealth(t *testing.T) {
	server := newTestServer(t, toolkitmcp.Options{})
	t.Setenv("TEST_MCP_TOKEN", "")
	t.Setenv("TEST_MCP_TOKEN_FILE", "")
	if _, err := server.HTTPHandler(toolkitmcp.HTTPOptions{TokenEnv: "TEST_MCP_TOKEN", TokenFileEnv: "TEST_MCP_TOKEN_FILE"}); err == nil {
		t.Fatal("expected missing token error")
	}

	t.Setenv("TEST_MCP_TOKEN", "secret-token")
	handler, err := server.HTTPHandler(toolkitmcp.HTTPOptions{TokenEnv: "TEST_MCP_TOKEN"})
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
	if err := os.WriteFile(path, []byte("file-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_MCP_TOKEN", "")
	t.Setenv("TEST_MCP_TOKEN_FILE", path)
	if _, err := server.HTTPHandler(toolkitmcp.HTTPOptions{TokenEnv: "TEST_MCP_TOKEN", TokenFileEnv: "TEST_MCP_TOKEN_FILE"}); err != nil {
		t.Fatalf("token file: %v", err)
	}
}

func TestHTTPTokenFromFileAuthorizes(t *testing.T) {
	server := newTestServer(t, toolkitmcp.Options{})
	path := t.TempDir() + "/token"
	if err := os.WriteFile(path, []byte("file-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_MCP_TOKEN", "")
	t.Setenv("TEST_MCP_TOKEN_FILE", path)
	handler, err := server.HTTPHandler(toolkitmcp.HTTPOptions{TokenEnv: "TEST_MCP_TOKEN", TokenFileEnv: "TEST_MCP_TOKEN_FILE"})
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:             httpServer.URL + "/mcp",
		HTTPClient:           &http.Client{Transport: bearerTransport{token: "file-token"}},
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

func TestStdioTransport(t *testing.T) {
	command := exec.Command(os.Args[0], "-test.run=^TestStdioHelperProcess$")
	command.Env = append(os.Environ(), "TOOLKIT_MCP_TEST_STDIO=1")
	client := mcp.NewClient(&mcp.Implementation{Name: "stdio-client", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &mcp.CommandTransport{Command: command}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "echo", Arguments: map[string]any{"limit": "12", "name": "stdio"}})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("tool error: %s", toolText(result))
	}
	var output echoOutput
	if err := json.Unmarshal([]byte(toolText(result)), &output); err != nil {
		t.Fatal(err)
	}
	if output.Limit != 12 || output.Name != "stdio" {
		t.Fatalf("output = %+v", output)
	}
}

func TestStdioHelperProcess(t *testing.T) {
	if os.Getenv("TOOLKIT_MCP_TEST_STDIO") != "1" {
		return
	}
	server := toolkitmcp.New(toolkitmcp.Options{Name: "stdio-test", Version: "1"})
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{Name: "echo", Description: "Echo a name and a bounded limit."}, func(_ context.Context, input echoInput) (echoOutput, error) {
		return echoOutput{Limit: input.Limit, Name: input.Name}, nil
	})
	if err := server.ServeStdio(context.Background()); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}
