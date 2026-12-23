package mcp

import (
	"context"
	"errors"

	"github.com/eduvhc/connectors/kit/mcpserver"
	"github.com/eduvhc/connectors/teams/internal/app"
)

func (t *toolset) cacheStatus(ctx context.Context, _ noInput) (app.CacheStatus, error) {
	if t.options.OpenReadStore == nil {
		return app.CacheStatus{}, mcpserver.Faultf("local cache is not configured")
	}
	store, err := t.options.OpenReadStore(t.config())
	if err != nil {
		if errors.Is(err, app.ErrCacheNotFound) {
			return app.CacheStatus{}, mcpserver.Faultf("cache not found; run tms sync first")
		}
		return app.CacheStatus{}, err
	}
	defer store.Close()
	return app.NewService(nil, store).Status(ctx)
}
