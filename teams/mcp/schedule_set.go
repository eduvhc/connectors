package mcp

import (
	"context"
	"errors"

	"github.com/eduvhc/connectors/kit/mcpserver"
	"github.com/eduvhc/connectors/teams/internal/keepalive"
)

func (t *schedules) set(_ context.Context, request keepalive.Request) (keepalive.View, error) {
	view, err := t.control.Set(request, t.now())
	return view, scheduleFault(err)
}

func scheduleFault(err error) error {
	if err == nil {
		return nil
	}
	var invalid *keepalive.InvalidError
	if errors.As(err, &invalid) {
		return mcpserver.Faultf("%s", invalid.Message)
	}
	return mcpserver.Faultf("the working hours could not be saved")
}
