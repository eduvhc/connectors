package mcpserver_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/eduvhc/connectors/kit/mcpserver"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestDefaultErrorTextIsGenericAndLogged(t *testing.T) {
	var logs bytes.Buffer
	server := mcpserver.New(mcpserver.Options{Name: "safe", Version: "1", Logger: slog.New(slog.NewTextHandler(&logs, nil))})
	mcpserver.AddTool(server, mcpserver.ToolSpec{Name: "boom", Description: "Fail."}, func(context.Context, struct{}) (struct{}, error) {
		return struct{}{}, errors.New("dial tcp 10.0.0.5: password=hunter2")
	})
	result, err := connectHTTP(t, server, "secret-token-for-tests").CallTool(context.Background(), &mcp.CallToolParams{Name: "boom"})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError || toolText(result) != "internal error; see server logs" {
		t.Fatalf("text = %q", toolText(result))
	}
	if !strings.Contains(logs.String(), "hunter2") {
		t.Fatalf("real error not logged: %q", logs.String())
	}
}

func TestDuplicateToolNamePanics(t *testing.T) {
	server := newTestServer(t, mcpserver.Options{})
	defer func() {
		if recover() == nil {
			t.Fatal("duplicate tool name accepted")
		}
	}()
	mcpserver.AddTool(server, mcpserver.ToolSpec{Name: "echo"}, func(context.Context, struct{}) (struct{}, error) {
		return struct{}{}, nil
	})
}

func TestWireLimitCountsTheStructuredCopy(t *testing.T) {
	observed := make(chan mcpserver.ToolCall, 4)
	server := mcpserver.New(mcpserver.Options{
		Name: "wire", Version: "1", MaxResultBytes: 1000, MaxWireBytes: 150,
		Observe: func(_ context.Context, call mcpserver.ToolCall) { observed <- call },
	})
	mcpserver.AddTool(server, mcpserver.ToolSpec{Name: "size", Description: "Return n bytes."}, func(_ context.Context, input echoInput) (map[string]string, error) {
		return map[string]string{"v": strings.Repeat("x", input.Limit)}, nil
	})
	session := connectHTTP(t, server, "secret-token-for-tests")
	small, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "size", Arguments: map[string]any{"limit": 20}})
	if err != nil || small.IsError {
		t.Fatalf("small = %v %v", small, err)
	}
	if call := <-observed; call.ResultBytes < 2*len(`{"v":"`+strings.Repeat("x", 20)+`"}`) {
		t.Fatalf("ResultBytes = %d does not count both copies", call.ResultBytes)
	}
	big, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "size", Arguments: map[string]any{"limit": 100}})
	if err != nil || !big.IsError || !strings.Contains(toolText(big), "wire") {
		t.Fatalf("big = %v %v", big, err)
	}
}
