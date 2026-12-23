package update

import "context"

type Service interface {
	Config() Config
	Check(ctx context.Context) (Result, error)
	Apply(ctx context.Context) (Result, error)
	Rollback(ctx context.Context) (Result, error)
}
