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
	"github.com/eduvhc/connectors/teams/client"
	servermcp "github.com/eduvhc/connectors/teams/mcp"
)

func (a *App) mcpCommand(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(a.err)
	httpAddr := fs.String("http", "", "serve Streamable HTTP on this loopback address")
	if fs.Parse(cliapp.ReorderFlags(args, map[string]bool{"http": true})) != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(a.err, "usage: tms mcp [--http ADDR]")
		return 2
	}
	server := a.mcpServer()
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

func (a *App) mcpServer() *mcpserver.Server {
	return servermcp.NewServer(servermcp.Options{
		Version:       a.version,
		Config:        client.DefaultConfig,
		Client:        func(cfg client.Config) servermcp.Backend { return a.client(cfg) },
		OpenStore:     a.openStore,
		OpenReadStore: a.openReadStore,
		SafeError:     servermcp.SafeError,
		Observe:       observeMCPTool,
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
