package mcpserver_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/eduvhc/connectors/kit/mcpserver"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestErrorMappingResultLimitAndObserver(t *testing.T) {
	errSecret := errors.New("secret-detail")
	observed := make(chan mcpserver.ToolCall, 8)
	server := mcpserver.New(mcpserver.Options{
		Name:           "errors",
		Version:        "1",
		MaxResultBytes: 32,
		ErrorText: func(err error) string {
			if errors.Is(err, errSecret) {
				return "safe error"
			}
			return err.Error()
		},
		Observe: func(_ context.Context, call mcpserver.ToolCall) {
			observed <- call
		},
	})
	mcpserver.AddTool(server, mcpserver.ToolSpec{Name: "fault", Description: "Return an expected fault."}, func(context.Context, struct{}) (struct{}, error) {
		return struct{}{}, mcpserver.Faultf("use a smaller range")
	})
	mcpserver.AddTool(server, mcpserver.ToolSpec{Name: "mapped", Description: "Return a mapped domain error."}, func(context.Context, struct{}) (struct{}, error) {
		return struct{}{}, errSecret
	})
	mcpserver.AddTool(server, mcpserver.ToolSpec{Name: "large", Description: "Return a large result."}, func(context.Context, struct{}) (map[string]string, error) {
		return map[string]string{"value": strings.Repeat("x", 100)}, nil
	})
	session := connectHTTP(t, server, "secret-token-for-tests")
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

	seen := map[string]mcpserver.ToolCall{}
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
