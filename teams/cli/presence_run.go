package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/keepalive"
	"go.opentelemetry.io/otel"
)

const presenceUsage = "usage: tms presence status|run|health|events [N]"

func newController(cfg client.Config, endpointID string, policy client.PresencePolicy) keepalive.Stepper {
	return client.NewClient(cfg).NewPresenceController(endpointID, policy)
}

func (a *App) presenceRun(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("presence run", flag.ContinueOnError)
	fs.SetOutput(a.err)
	interval := fs.Duration("interval", keepalive.DefaultInterval, "time between presence rounds")
	mcpAddr := fs.String("mcp", "", "also serve the working-hours tools over Streamable HTTP on this address")
	if fs.Parse(args) != nil {
		return 2
	}
	schedule, err := keepalive.ScheduleFromEnv(os.Getenv)
	if err != nil {
		fmt.Fprintln(a.err, "tms presence run:", err)
		return 2
	}
	cfg := client.DefaultConfig()
	store := keepalive.NewStore(cfg.DataDir)
	state := store.Load()
	events := keepalive.NewEvents(store.EventsPath(), nil)
	source := &keepalive.Source{Default: schedule, Store: store, Events: events}
	metrics, gauges, err := keepalive.NewMetrics(otel.Meter(keepalive.MeterName), source, nil)
	if err != nil {
		fmt.Fprintln(a.err, "tms presence run:", err)
		return 1
	}
	policy := &keepalive.Policy{Schedule: source, State: &state, Events: events, Metrics: metrics}
	runner := &keepalive.Runner{
		Step:     a.controller(cfg, state.EndpointID, policy),
		Policy:   policy,
		Store:    store,
		Events:   events,
		State:    &state,
		Metrics:  metrics,
		Gauges:   gauges,
		Interval: *interval,
	}
	return a.servePresence(ctx, runner, source, strings.TrimSpace(*mcpAddr))
}
