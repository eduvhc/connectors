package mcpserver

import (
	"context"

	"github.com/eduvhc/connectors/kit/update"
)

type noInput struct{}

const restartAdvice = "The running server stays the old version until the client restarts or reconnects; then make one test call, and if it fails call update_rollback and reconnect."

func registerUpdate(server *Server, service update.Service) {
	cfg := service.Config()
	binary := cfg.Binary
	AddTool(server, ToolSpec{
		Name:        "update_check",
		Description: "Check whether a newer " + binary + " release exists. Changes nothing.",
		Source:      binary + " update --check",
	}, updateHandler(service.Check))
	if !cfg.AllowWrite {
		return
	}
	AddTool(server, ToolSpec{
		Name:        "update_apply",
		Description: "Install the latest " + binary + " release, keeping the old binary. " + restartAdvice,
		Source:      binary + " update",
		Write:       true,
	}, updateHandler(service.Apply))
	AddTool(server, ToolSpec{
		Name:        "update_rollback",
		Description: "Restore the previous " + binary + " binary. " + restartAdvice,
		Source:      binary + " update --rollback",
		Write:       true,
	}, updateHandler(service.Rollback))
}

func updateHandler(run func(context.Context) (update.Result, error)) Handler[noInput, update.Result] {
	return func(ctx context.Context, _ noInput) (update.Result, error) {
		result, err := run(ctx)
		if err != nil {
			return update.Result{}, Faultf("%s", err.Error())
		}
		return result, nil
	}
}
