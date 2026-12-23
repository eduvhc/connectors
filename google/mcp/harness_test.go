package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eduvhc/connectors/google/client"
	"github.com/eduvhc/connectors/kit/command"
	"github.com/eduvhc/connectors/kit/mcpserver"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type fakeCall struct {
	Method string
	Params map[string]any
	Body   map[string]any
	Output string
}

type fakeRunner struct {
	mu        sync.Mutex
	calls     []fakeCall
	responses map[string]func(fakeCall) string
}

func (f *fakeRunner) Output(_ context.Context, cmd command.Command) ([]byte, error) {
	call := fakeCall{}
	var positional []string
	for index := 0; index < len(cmd.Args); index++ {
		switch cmd.Args[index] {
		case "--params":
			index++
			_ = json.Unmarshal([]byte(cmd.Args[index]), &call.Params)
		case "--json":
			index++
			_ = json.Unmarshal([]byte(cmd.Args[index]), &call.Body)
		case "--output":
			index++
			call.Output = cmd.Args[index]
		default:
			positional = append(positional, cmd.Args[index])
		}
	}
	call.Method = strings.Join(positional, ".")
	f.mu.Lock()
	f.calls = append(f.calls, call)
	respond := f.responses[call.Method]
	f.mu.Unlock()
	if respond == nil {
		return nil, fmt.Errorf("unexpected call %s", call.Method)
	}
	return []byte(respond(call)), nil
}

func (f *fakeRunner) find(method string) []fakeCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	var found []fakeCall
	for _, call := range f.calls {
		if call.Method == method {
			found = append(found, call)
		}
	}
	return found
}

func newHarness(t *testing.T, responses map[string]func(fakeCall) string) (*fakeRunner, *sdk.ClientSession) {
	t.Helper()
	fake := &fakeRunner{responses: responses}
	gwsClient := client.New("/usr/local/bin/gws", nil)
	gwsClient.Runner = fake
	lisbon, _ := time.LoadLocation("Europe/Lisbon")
	tools := New(gwsClient, lisbon)
	tools.now = func() time.Time { return time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC) }
	server := mcpserver.New(mcpserver.Options{Name: "gmcp", Version: "test", ErrorText: ErrorText})
	Register(server, tools)
	t.Setenv("TEST_TOKEN", "harness-token-0123")
	handler, err := server.HTTPHandler(mcpserver.HTTPOptions{TokenEnv: "TEST_TOKEN"})
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(handler)
	t.Cleanup(httpServer.Close)
	mcpClient := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil)
	clientSession, err := mcpClient.Connect(context.Background(), &sdk.StreamableClientTransport{
		Endpoint:             httpServer.URL + "/mcp",
		HTTPClient:           &http.Client{Transport: bearer{}},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = clientSession.Close() })
	return fake, clientSession
}

type bearer struct{}

func (bearer) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	clone.Header.Set("Authorization", "Bearer harness-token-0123")
	return http.DefaultTransport.RoundTrip(clone)
}

func call(t *testing.T, session *sdk.ClientSession, name string, arguments map[string]any) (string, bool) {
	t.Helper()
	result, err := session.CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		t.Fatal(err)
	}
	var parts []string
	for _, content := range result.Content {
		if text, ok := content.(*sdk.TextContent); ok {
			parts = append(parts, text.Text)
		}
	}
	return strings.Join(parts, ""), result.IsError
}

func decode[T any](t *testing.T, text string) T {
	t.Helper()
	var value T
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		t.Fatalf("decode %q: %v", text, err)
	}
	return value
}

func encode(s string) string {
	return base64.URLEncoding.EncodeToString([]byte(s))
}

type runnerFunc func(context.Context, command.Command) ([]byte, error)

func (f runnerFunc) Output(ctx context.Context, cmd command.Command) ([]byte, error) {
	return f(ctx, cmd)
}
