package command

import (
	"context"
	"errors"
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
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			for rest := index; rest < len(items); rest++ {
				errs[rest] = ctx.Err()
			}
			wait.Wait()
			return nil, firstError(errs)
		}
		wait.Add(1)
		go func() {
			defer wait.Done()
			defer func() { <-slots }()
			results[index], errs[index] = call(ctx, item)
			if errs[index] != nil {
				cancel()
			}
		}()
	}
	wait.Wait()
	if err := firstError(errs); err != nil {
		return nil, err
	}
	return results, nil
}

func firstError(errs []error) error {
	for _, err := range errs {
		if err != nil && !errors.Is(err, context.Canceled) {
			return err
		}
	}
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
