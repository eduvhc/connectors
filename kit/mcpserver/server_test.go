package mcpserver_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/eduvhc/connectors/kit/mcpserver"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestToolsAreReadOnlyAndTyped(t *testing.T) {
	server := newTestServer(t, mcpserver.Options{})
	session := connectHTTP(t, server, "secret-token-for-tests")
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
		{"whole float", map[string]any{"limit": 7.0, "name": "a"}, 7},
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
	server := mcpserver.New(mcpserver.Options{Name: "write", Version: "1"})
	mcpserver.AddTool(server, mcpserver.ToolSpec{Name: "draft", Description: "Write a draft.", Write: true}, func(context.Context, struct{}) (struct{}, error) {
		return struct{}{}, nil
	})
	mcpserver.AddTool(server, mcpserver.ToolSpec{Name: "trash", Description: "Move to trash.", Write: true, Destructive: true}, func(context.Context, struct{}) (struct{}, error) {
		return struct{}{}, nil
	})
	mcpserver.AddTool(server, mcpserver.ToolSpec{Name: "read", Description: "Read.", Destructive: true}, func(context.Context, struct{}) (struct{}, error) {
		return struct{}{}, nil
	})
	session := connectHTTP(t, server, "secret-token-for-tests")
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
