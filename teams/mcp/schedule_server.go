package mcp

import (
	"context"
	"time"

	"github.com/eduvhc/connectors/kit/mcpserver"
	"github.com/eduvhc/connectors/teams/internal/keepalive"
)

type ScheduleControl interface {
	Describe(now time.Time) keepalive.View
	Set(request keepalive.Request, now time.Time) (keepalive.View, error)
	Reset(now time.Time) (keepalive.View, error)
}

type ScheduleOptions struct {
	Version string
	Control ScheduleControl
	Now     func() time.Time
	Observe func(ctx context.Context, call mcpserver.ToolCall)
}

type schedules struct {
	control ScheduleControl
	now     func() time.Time
}

func NewScheduleServer(options ScheduleOptions) *mcpserver.Server {
	now := options.Now
	if now == nil {
		now = time.Now
	}
	server := mcpserver.New(mcpserver.Options{Name: "tms-presence", Version: options.Version, Observe: options.Observe})
	tools := &schedules{control: options.Control, now: now}
	mcpserver.AddTool(server, mcpserver.ToolSpec{
		Name:        "schedule",
		Description: "Show when Teams presence is kept Online: the active working hours and their random slack, the defaults, today's actual window and whether the loop is healthy.",
		Source:      "tms presence run",
	}, tools.schedule)
	mcpserver.AddTool(server, mcpserver.ToolSpec{
		Name:        "schedule_set",
		Description: "Change when Teams presence is kept Online, from now on. Give from and until as HH:MM, slack_minutes for the random minutes added before the start and after the end each day (0 to 60), days such as mon-fri, and optionally through as the last date, YYYY-MM-DD. Omitted fields keep their current value, including an earlier through; through=none makes the hours permanent.",
		Source:      "tms presence run",
		Write:       true,
	}, tools.set)
	mcpserver.AddTool(server, mcpserver.ToolSpec{
		Name:        "schedule_reset",
		Description: "Go back to the default working hours from the deployment.",
		Source:      "tms presence run",
		Write:       true,
	}, tools.reset)
	return server
}
