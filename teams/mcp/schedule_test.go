package mcp_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/eduvhc/connectors/kit/mcpserver"
	"github.com/eduvhc/connectors/teams/internal/keepalive"
	servermcp "github.com/eduvhc/connectors/teams/mcp"
)

func newScheduleServer(t *testing.T) (*testServer, *keepalive.Source) {
	t.Helper()
	env := map[string]string{"KEEP_ACTIVE_FROM": "0900", "KEEP_ACTIVE_UNTIL": "1800", "KEEP_ACTIVE_SLACK": "10"}
	defaults, err := keepalive.ScheduleFromEnv(func(key string) string { return env[key] })
	if err != nil {
		t.Fatal(err)
	}
	source := &keepalive.Source{Default: defaults, Store: keepalive.NewStore(t.TempDir())}
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	server := servermcp.NewScheduleServer(servermcp.ScheduleOptions{
		Version: "test",
		Control: source,
		Now:     func() time.Time { return now },
	})
	t.Setenv("TMS_MCP_TEST_TOKEN", "secret-token-for-tests")
	handler, err := server.HTTPHandler(mcpserver.HTTPOptions{TokenEnv: "TMS_MCP_TEST_TOKEN"})
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(handler)
	t.Cleanup(httpServer.Close)
	session, err := sdk.NewClient(&sdk.Implementation{Name: "test-client", Version: "1"}, nil).Connect(context.Background(), &sdk.StreamableClientTransport{
		Endpoint:             httpServer.URL + "/mcp",
		HTTPClient:           &http.Client{Transport: bearerTransport{token: "secret-token-for-tests"}},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return &testServer{server: server, sdk: session}, source
}

func TestScheduleToolsAreTheOnlyOnesAndOnlyTwoWrite(t *testing.T) {
	harness, _ := newScheduleServer(t)
	listed, err := harness.sdk.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	writes := map[string]bool{"schedule": false, "schedule_set": true, "schedule_reset": true}
	if len(listed.Tools) != len(writes) {
		t.Fatalf("tools = %d, want %d", len(listed.Tools), len(writes))
	}
	for _, tool := range listed.Tools {
		want, ok := writes[tool.Name]
		if !ok {
			t.Fatalf("unexpected tool %q", tool.Name)
		}
		if tool.Annotations == nil || tool.Annotations.ReadOnlyHint == want || (tool.Annotations.DestructiveHint != nil && *tool.Annotations.DestructiveHint) {
			t.Fatalf("%s annotations = %+v", tool.Name, tool.Annotations)
		}
		if strings.Contains(tool.Description, "\n") {
			t.Fatalf("%s description spans lines", tool.Name)
		}
	}
}

func TestScheduleSetChangesTheHoursAndReportsThem(t *testing.T) {
	harness, source := newScheduleServer(t)
	text, failed := harness.call(t, "schedule_set", map[string]any{"from": "08:30", "until": "18:15", "slack_minutes": "20", "days": "mon-fri"})
	if failed {
		t.Fatalf("set failed: %s", text)
	}
	view := decode[keepalive.View](t, text)
	if view.Source != "override" || view.Active.From != "08:30" || view.Active.Until != "18:15" || view.Active.SlackMinutes != 20 || view.Default.From != "09:00" {
		t.Fatalf("view = %+v", view)
	}
	if got := source.Current(time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)); got.Slack != 20 {
		t.Fatalf("the source did not change: %+v", got.Info())
	}
	text, _ = harness.call(t, "schedule", nil)
	if again := decode[keepalive.View](t, text); again.Source != "override" || again.Active.From != "08:30" {
		t.Fatalf("schedule = %+v", again)
	}
}

func TestScheduleSetExplainsABadRequestAndChangesNothing(t *testing.T) {
	harness, _ := newScheduleServer(t)
	text, failed := harness.call(t, "schedule_set", map[string]any{"from": "18:00", "until": "09:00"})
	if !failed || !strings.Contains(text, "at least 60 minutes") {
		t.Fatalf("failed=%v text=%q", failed, text)
	}
	text, _ = harness.call(t, "schedule", nil)
	if view := decode[keepalive.View](t, text); view.Source != "default" {
		t.Fatalf("view = %+v", view)
	}
}

func TestScheduleResetReturnsToTheDefaults(t *testing.T) {
	harness, _ := newScheduleServer(t)
	harness.call(t, "schedule_set", map[string]any{"from": "07:00"})
	text, failed := harness.call(t, "schedule_reset", nil)
	if failed {
		t.Fatalf("reset failed: %s", text)
	}
	if view := decode[keepalive.View](t, text); view.Source != "default" || view.Active.From != "09:00" {
		t.Fatalf("view = %+v", view)
	}
}
