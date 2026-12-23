package update

import (
	"context"

	"github.com/eduvhc/connectors/kit/mcpserver"
)

type Tool struct {
	Spec mcpserver.ToolSpec
	Add  func(*mcpserver.Server)
}

type noInput struct{}

const restartAdvice = "The running server stays the old version until the client restarts or reconnects; then make one test call, and if it fails call update_rollback and reconnect."

func Tools(service Service, allowWrite bool) []Tool {
	binary := service.Config().Binary
	tools := []Tool{
		tool(mcpserver.ToolSpec{
			Name:        "update_check",
			Description: "Check whether a newer " + binary + " release exists. Changes nothing.",
			Source:      binary + " update --check",
		}, service.Check),
	}
	if !allowWrite {
		return tools
	}
	return append(tools,
		tool(mcpserver.ToolSpec{
			Name:        "update_apply",
			Description: "Install the latest " + binary + " release, keeping the old binary. " + restartAdvice,
			Source:      binary + " update",
			Write:       true,
		}, service.Apply),
		tool(mcpserver.ToolSpec{
			Name:        "update_rollback",
			Description: "Restore the previous " + binary + " binary. " + restartAdvice,
			Source:      binary + " update --rollback",
			Write:       true,
		}, service.Rollback),
	)
}

func tool(spec mcpserver.ToolSpec, run func(context.Context) (Result, error)) Tool {
	return Tool{
		Spec: spec,
		Add: func(server *mcpserver.Server) {
			mcpserver.AddTool(server, spec, handler(run))
		},
	}
}

func handler(run func(context.Context) (Result, error)) mcpserver.Handler[noInput, Result] {
	return func(ctx context.Context, _ noInput) (Result, error) {
		result, err := run(ctx)
		if err != nil {
			return Result{}, mcpserver.Faultf("%s", err.Error())
		}
		return result, nil
	}
}
