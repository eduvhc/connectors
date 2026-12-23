package cli

import (
	"context"
	"fmt"

	"github.com/eduvhc/connectors/kit/mcpserver"
	"github.com/eduvhc/connectors/teams/internal/keepalive"
	servermcp "github.com/eduvhc/connectors/teams/mcp"
)

func (a *App) servePresence(ctx context.Context, runner *keepalive.Runner, source *keepalive.Source, mcpAddr string) int {
	stop := func() {}
	if mcpAddr != "" {
		server := servermcp.NewScheduleServer(servermcp.ScheduleOptions{
			Version: a.version,
			Control: source,
			Observe: observeMCPTool,
		})
		options := mcpserver.HTTPOptions{
			Addr:             mcpAddr,
			TokenEnv:         "TMS_MCP_TOKEN",
			TokenFileEnv:     "TMS_MCP_TOKEN_FILE",
			AllowNonLoopback: true,
		}
		if _, err := server.HTTPHandler(options); err != nil {
			fmt.Fprintln(a.err, "tms presence run:", err)
			return 1
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(ctx)
		served := make(chan struct{})
		go func() {
			defer close(served)
			if err := server.ServeHTTP(ctx, options); err != nil && ctx.Err() == nil {
				fmt.Fprintln(a.err, "tms presence: the working-hours tools stopped, presence keeps running:", err)
			}
		}()
		stop = func() {
			cancel()
			<-served
		}
	}
	err := runner.Run(ctx)
	stop()
	if err != nil {
		fmt.Fprintln(a.err, "tms presence run failed:", err)
		return 1
	}
	return 0
}
