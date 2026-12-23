package command_test

import (
	"context"
	"errors"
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
