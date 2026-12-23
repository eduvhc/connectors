package mcp

import (
	"context"

	"github.com/eduvhc/connectors/teams/internal/keepalive"
)

func (t *schedules) schedule(_ context.Context, _ noInput) (keepalive.View, error) {
	return t.control.Describe(t.now()), nil
}
