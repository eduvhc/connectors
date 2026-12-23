package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/eduvhc/connectors/kit/cliapp"
	"github.com/eduvhc/connectors/kit/mcpserver"
	"github.com/eduvhc/connectors/kit/update"
	"github.com/eduvhc/connectors/teams/client"
	servermcp "github.com/eduvhc/connectors/teams/mcp"
)

func (a *App) mcpCommand(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(a.err)
	httpAddr := fs.String("http", "", "serve Streamable HTTP on this loopback address")
	allowUpdate := fs.Bool("allow-update", false, "expose update_apply and update_rollback (or set TMS_ALLOW_UPDATE=1)")
	updateMax := fs.String("update-max", "", "refuse releases above MAJOR or MAJOR.MINOR (or set TMS_UPDATE_MAX)")
	if fs.Parse(cliapp.ReorderFlags(args, map[string]bool{"http": true, "update-max": true})) != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(a.err, "usage: tms mcp [--http ADDR] [--allow-update] [--update-max VERSION]")
		return 2
	}
	updateConfig := UpdateConfig(a.version)
	updateConfig.Max = *updateMax
	server := a.mcpServer(a.updater(updateConfig), update.Allowed(updateConfig, *allowUpdate))
	var err error
	if address := strings.TrimSpace(*httpAddr); address != "" {
		err = server.ServeHTTP(ctx, mcpserver.HTTPOptions{
			Addr:         address,
			TokenEnv:     "TMS_MCP_TOKEN",
			TokenFileEnv: "TMS_MCP_TOKEN_FILE",
		})
	} else {
		err = server.ServeStdio(ctx)
	}
	if err == nil || errors.Is(err, context.Canceled) {
		return 0
	}
	fmt.Fprintln(a.err, "tms mcp failed:", err)
	return 1
}

func (a *App) mcpServer(updater update.Service, allowUpdate bool) *mcpserver.Server {
	return servermcp.NewServer(servermcp.Options{
		Version:       a.version,
		Config:        client.DefaultConfig,
		Client:        func(cfg client.Config) servermcp.Backend { return a.client(cfg) },
		OpenStore:     a.openStore,
		OpenReadStore: a.openReadStore,
		SafeError:     servermcp.SafeError,
		Observe:       observeMCPTool,
		Update:        updater,
		AllowUpdate:   allowUpdate,
	})
}

func observeMCPTool(ctx context.Context, call mcpserver.ToolCall) {
	ended := time.Now()
	started := ended.Add(-call.Duration)
	tracer := otel.Tracer("github.com/eduvhc/connectors/teams")
	_, span := tracer.Start(ctx, "mcp tool "+call.Name,
		trace.WithTimestamp(started),
		trace.WithAttributes(
			attribute.String("mcp.tool.name", call.Name),
			attribute.Float64("mcp.tool.duration_ms", float64(call.Duration)/float64(time.Millisecond)),
			attribute.Int("mcp.tool.result_bytes", call.ResultBytes),
		),
	)
	if call.Failed {
		span.SetStatus(codes.Error, "tool call failed")
	}
	span.End(trace.WithTimestamp(ended))
}
