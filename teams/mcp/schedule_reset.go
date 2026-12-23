package mcp

import (
	"context"

	"github.com/eduvhc/connectors/teams/internal/keepalive"
)

func (t *schedules) reset(_ context.Context, _ noInput) (keepalive.View, error) {
	view, err := t.control.Reset(t.now())
	return view, scheduleFault(err)
}
