package cli

import (
	"context"
	"strings"
	"testing"
)

func TestPresenceToolsServeOnEveryInterface(t *testing.T) {
	t.Setenv("TMS_MCP_TOKEN", "secret-token-for-tests")
	ctx, cancel := context.WithCancel(context.Background())
	app, errBuf, _ := presenceServeApp(t, cancel)
	if code := app.Run(ctx, []string{"presence", "run", "--mcp", "0.0.0.0:0", "--interval", "1h"}); code != 0 {
		t.Fatalf("code=%d err=%q", code, errBuf.String())
	}
	if strings.Contains(errBuf.String(), "stopped") {
		t.Fatalf("the working-hours tools did not serve: %q", errBuf.String())
	}
}
