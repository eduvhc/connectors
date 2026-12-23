package mcp

import (
	"context"

	"github.com/eduvhc/connectors/teams/client"
)

type noInput struct{}

func (t *toolset) status(ctx context.Context, _ noInput) (client.AuthStatus, error) {
	return t.backend(t.config()).AuthStatus(ctx), nil
}
