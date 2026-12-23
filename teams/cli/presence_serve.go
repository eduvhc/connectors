package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/eduvhc/connectors/kit/mcpserver"
	"github.com/eduvhc/connectors/teams/internal/keepalive"
	servermcp "github.com/eduvhc/connectors/teams/mcp"
)

func (a *App) servePresence(ctx context.Context, runner *keepalive.Runner, source *keepalive.Source, mcpAddr string) int {
	if mcpAddr == "" {
		if err := runner.Run(ctx); err != nil {
			fmt.Fprintln(a.err, "tms presence run failed:", err)
			return 1
		}
		return 0
	}
	server := servermcp.NewScheduleServer(servermcp.ScheduleOptions{
		Version: a.version,
		Control: source,
		Observe: observeMCPTool,
	})
	options := mcpserver.HTTPOptions{
		Addr:         mcpAddr,
		TokenEnv:     "TMS_MCP_TOKEN",
		TokenFileEnv: "TMS_MCP_TOKEN_FILE",
	}
	if _, err := server.HTTPHandler(options); err != nil {
		fmt.Fprintln(a.err, "tms presence run:", err)
		return 1
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	served := make(chan error, 1)
	go func() { served <- server.ServeHTTP(ctx, options) }()
	ran := make(chan error, 1)
	go func() { ran <- runner.Run(ctx) }()
	var failure error
	select {
	case failure = <-served:
		cancel()
		<-ran
	case failure = <-ran:
		cancel()
		<-served
	}
	if failure != nil && !errors.Is(failure, context.Canceled) {
		fmt.Fprintln(a.err, "tms presence run failed:", failure)
		return 1
	}
	return 0
}
