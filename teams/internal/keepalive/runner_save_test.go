package keepalive

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func TestRunnerReportsAFailingSaveOncePerError(t *testing.T) {
	now := at("2026-12-23", 10, 0)
	runner, _ := newRunner(t, &fakeStep{errs: []error{nil}}, &now)
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	runner.Store = &Store{dir: filepath.Join(blocked, "sub")}
	runner.round(context.Background())
	runner.round(context.Background())
	lines := strings.Join(Tail(runner.Events.path, 0), "\n")
	if strings.Count(lines, EventStateSaveFailed) != 1 {
		t.Fatalf("one event expected: %s", lines)
	}
	runner.Store = NewStore(t.TempDir())
	runner.round(context.Background())
	runner.Store = &Store{dir: filepath.Join(blocked, "sub")}
	runner.round(context.Background())
	if lines = strings.Join(Tail(runner.Events.path, 0), "\n"); strings.Count(lines, EventStateSaveFailed) != 2 {
		t.Fatalf("a recovered save reports a later failure again: %s", lines)
	}
}

func TestTickDurationUsesTheRealClock(t *testing.T) {
	f := newMetricsFixture(t, &slowStep{delay: 20 * time.Millisecond})
	frozen := at("2026-12-23", 10, 0)
	f.runner.Now = func() time.Time { return frozen.Add(-24 * time.Hour) }
	f.runner.round(context.Background())
	var data metricdata.ResourceMetrics
	if err := f.reader.Collect(context.Background(), &data); err != nil {
		t.Fatal(err)
	}
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			if histogram, ok := m.Data.(metricdata.Histogram[float64]); ok {
				if sum := histogram.DataPoints[0].Sum; sum < 0.02 || sum > 5 {
					t.Fatalf("duration %v s must come from a real monotonic start", sum)
				}
				return
			}
		}
	}
	t.Fatal("no duration recorded")
}

type slowStep struct{ delay time.Duration }

func (s *slowStep) Step(context.Context, time.Time) error {
	time.Sleep(s.delay)
	return nil
}
