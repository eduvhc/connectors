package command

import (
	"context"
	"sync"
)

func Parallel[T, R any](ctx context.Context, items []T, limit int, call func(context.Context, T) (R, error)) ([]R, error) {
	if limit <= 0 {
		limit = 1
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make([]R, len(items))
	errs := make([]error, len(items))
	slots := make(chan struct{}, limit)
	var wait sync.WaitGroup
	for index, item := range items {
		wait.Add(1)
		go func() {
			defer wait.Done()
			select {
			case slots <- struct{}{}:
			case <-ctx.Done():
				errs[index] = ctx.Err()
				return
			}
			defer func() { <-slots }()
			results[index], errs[index] = call(ctx, item)
			if errs[index] != nil {
				cancel()
			}
		}()
	}
	wait.Wait()
	for _, err := range errs {
		if err != nil && err != context.Canceled {
			return nil, err
		}
	}
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return results, nil
}
