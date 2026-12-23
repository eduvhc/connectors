package mcpserver_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"testing"

	"github.com/eduvhc/connectors/kit/mcpserver"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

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
	server := mcpserver.New(mcpserver.Options{Name: "stdio-test", Version: "1"})
	mcpserver.AddTool(server, mcpserver.ToolSpec{Name: "echo", Description: "Echo a name and a bounded limit."}, func(_ context.Context, input echoInput) (echoOutput, error) {
		return echoOutput{Limit: input.Limit, Name: input.Name}, nil
	})
	if err := server.ServeStdio(context.Background()); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}
