package command_test

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eduvhc/connectors/kit/command"
)

func TestParallelKeepsOrderAndLimit(t *testing.T) {
	var running, peak atomic.Int32
	results, err := command.Parallel(context.Background(), []int{1, 2, 3, 4, 5, 6}, 2, func(_ context.Context, n int) (int, error) {
		now := running.Add(1)
		for {
			old := peak.Load()
			if now <= old || peak.CompareAndSwap(old, now) {
				break
			}
		}
		time.Sleep(10 * time.Millisecond)
		running.Add(-1)
		return n * 10, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for index, value := range results {
		if value != (index+1)*10 {
			t.Fatalf("results = %v", results)
		}
	}
	if peak.Load() > 2 {
		t.Fatalf("peak = %d, want at most 2", peak.Load())
	}
}

func TestParallelReturnsFirstRealError(t *testing.T) {
	failure := errors.New("boom")
	_, err := command.Parallel(context.Background(), []int{1, 2, 3}, 3, func(ctx context.Context, n int) (int, error) {
		if n == 2 {
			return 0, failure
		}
		<-ctx.Done()
		return 0, ctx.Err()
	})
	if !errors.Is(err, failure) {
		t.Fatalf("err = %v", err)
	}
}

func TestParallelStartsOnlyLimitGoroutinesAndMatchesWrappedCancel(t *testing.T) {
	var started atomic.Int32
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, err := command.Parallel(context.Background(), make([]int, 50), 2, func(context.Context, int) (int, error) {
			started.Add(1)
			<-release
			return 0, nil
		})
		done <- err
	}()
	time.Sleep(100 * time.Millisecond)
	if got := started.Load(); got > 2 {
		t.Fatalf("started %d calls with limit 2", got)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := command.Parallel(ctx, []int{1}, 1, func(ctx context.Context, _ int) (int, error) {
		return 0, fmt.Errorf("wrapped: %w", ctx.Err())
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}
