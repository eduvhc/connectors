package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestMCPUsageAndHTTPRequiresToken(t *testing.T) {
	t.Setenv("TMS_MCP_TOKEN", "")
	t.Setenv("TMS_MCP_TOKEN_FILE", "")
	var out, errBuf bytes.Buffer
	app := NewApp("test", &out, &errBuf)
	if code := app.Run(context.Background(), []string{"mcp", "extra"}); code != 2 || !strings.Contains(errBuf.String(), "usage: tms mcp") {
		t.Fatalf("mcp positional args = %d out=%q err=%q", code, out.String(), errBuf.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := app.Run(context.Background(), []string{"mcp", "--http", "127.0.0.1:0"}); code != 1 || !strings.Contains(errBuf.String(), "TMS_MCP_TOKEN") {
		t.Fatalf("mcp missing token = %d out=%q err=%q", code, out.String(), errBuf.String())
	}
}
