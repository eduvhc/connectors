package cli

import (
	"bytes"
	"context"
	"net"
	"strings"
	"testing"

	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/keepalive"
)

func presenceServeApp(t *testing.T, cancel context.CancelFunc) (*App, *bytes.Buffer, *onceStepper) {
	t.Helper()
	t.Setenv("TMS_DATA_DIR", t.TempDir())
	t.Setenv("KEEP_ACTIVE_DAYS", "1 2 3 4 5 6 7")
	t.Setenv("KEEP_ACTIVE_FROM", "0000")
	t.Setenv("KEEP_ACTIVE_UNTIL", "2359")
	var errBuf bytes.Buffer
	app := NewApp("test", nil, &errBuf)
	stepper := &onceStepper{cancel: cancel}
	app.controller = func(_ client.Config, _ string, policy client.PresencePolicy) keepalive.Stepper {
		stepper.policy = policy
		return stepper
	}
	return app, &errBuf, stepper
}

func TestPresenceRunWithMCPNeedsAToken(t *testing.T) {
	t.Setenv("TMS_MCP_TOKEN", "")
	t.Setenv("TMS_MCP_TOKEN_FILE", "")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	app, errBuf, _ := presenceServeApp(t, cancel)
	if code := app.Run(ctx, []string{"presence", "run", "--mcp", "127.0.0.1:0", "--interval", "1h"}); code != 1 || !strings.Contains(errBuf.String(), "TMS_MCP_TOKEN") {
		t.Fatalf("code=%d err=%q", code, errBuf.String())
	}
}

func TestPresenceRunWithMCPServesUntilStopped(t *testing.T) {
	t.Setenv("TMS_MCP_TOKEN", "secret-token-for-tests")
	ctx, cancel := context.WithCancel(context.Background())
	app, errBuf, stepper := presenceServeApp(t, cancel)
	if code := app.Run(ctx, []string{"presence", "run", "--mcp", "127.0.0.1:0", "--interval", "1h"}); code != 0 {
		t.Fatalf("code=%d err=%q", code, errBuf.String())
	}
	if stepper.calls != 1 {
		t.Fatalf("the loop ran %d rounds", stepper.calls)
	}
}

func TestPresenceKeepsRunningWhenTheToolsCannotBind(t *testing.T) {
	t.Setenv("TMS_MCP_TOKEN", "secret-token-for-tests")
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	ctx, cancel := context.WithCancel(context.Background())
	app, errBuf, stepper := presenceServeApp(t, cancel)
	if code := app.Run(ctx, []string{"presence", "run", "--mcp", taken.Addr().String(), "--interval", "1h"}); code != 0 {
		t.Fatalf("code=%d err=%q", code, errBuf.String())
	}
	if stepper.calls != 1 {
		t.Fatalf("the loop ran %d rounds", stepper.calls)
	}
}
