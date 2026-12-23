package mcp

import (
	"context"
	"errors"

	"github.com/eduvhc/connectors/kit/mcpserver"
	"github.com/eduvhc/connectors/teams/internal/keepalive"
)

type scheduleSetInput struct {
	From         string `json:"from,omitempty" jsonschema:"start of the working day as HH:MM, for example 08:30"`
	Until        string `json:"until,omitempty" jsonschema:"end of the working day as HH:MM, at least 60 minutes after from"`
	SlackMinutes *int   `json:"slack_minutes,omitempty" jsonschema:"random minutes added before the start and after the end each day, 0 to 60; 0 means none"`
	Days         string `json:"days,omitempty" jsonschema:"working days, such as mon-fri, mon wed fri or 1-5"`
	Through      string `json:"through,omitempty" jsonschema:"last date these hours apply, YYYY-MM-DD, at most 90 days ahead; after it the defaults return"`
}

func (t *schedules) set(_ context.Context, input scheduleSetInput) (keepalive.View, error) {
	view, err := t.control.Set(keepalive.Request{
		From:         input.From,
		Until:        input.Until,
		SlackMinutes: input.SlackMinutes,
		Days:         input.Days,
		Through:      input.Through,
	}, t.now())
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
