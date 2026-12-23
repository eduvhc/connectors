package update

import "context"

type Source interface {
	Latest(ctx context.Context, accept func(version string) bool) (Release, error)
	Download(ctx context.Context, assetURL string, limit int64) ([]byte, error)
}
