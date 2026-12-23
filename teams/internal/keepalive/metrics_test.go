package keepalive

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/eduvhc/connectors/teams/client"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

type metricsFixture struct {
	reader *sdkmetric.ManualReader
	runner *Runner
	state  *State
	now    *time.Time
}

func newMetricsFixture(t *testing.T, step Stepper) metricsFixture {
	t.Helper()
	now := at("2026-12-23", 10, 0)
	reader := sdkmetric.NewManualReader()
	meter := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)).Meter(MeterName)
	runner, state := newRunner(t, step, &now)
	metrics, gauges, err := NewMetrics(meter, runner.Policy.Schedule, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	runner.Metrics, runner.Gauges, runner.Policy.Metrics = metrics, gauges, metrics
	return metricsFixture{reader: reader, runner: runner, state: state, now: &now}
}

func (f metricsFixture) collect(t *testing.T) (map[string]map[string]int64, int) {
	t.Helper()
	var data metricdata.ResourceMetrics
	if err := f.reader.Collect(context.Background(), &data); err != nil {
		t.Fatal(err)
	}
	values := map[string]map[string]int64{}
	series := 0
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			values[m.Name] = map[string]int64{}
			switch data := m.Data.(type) {
			case metricdata.Gauge[int64]:
				for _, point := range data.DataPoints {
					values[m.Name][label(point.Attributes)] = point.Value
					series++
				}
			case metricdata.Sum[int64]:
				for _, point := range data.DataPoints {
					values[m.Name][label(point.Attributes)] = point.Value
					series++
				}
			case metricdata.Histogram[float64]:
				for _, point := range data.DataPoints {
					values[m.Name][label(point.Attributes)] = int64(point.Count)
					series++
				}
			}
		}
	}
	return values, series
}

func label(set attribute.Set) string {
	if set.Len() == 0 {
		return ""
	}
	iterator := set.Iter()
	iterator.Next()
	return iterator.Attribute().Value.AsString()
}

type statusStep struct {
	policy *Policy
	status client.PresenceStatus
	err    error
}

func (s *statusStep) Step(ctx context.Context, now time.Time) error {
	if s.err != nil {
		return s.err
	}
	_, err := s.policy.Decide(ctx, s.status, now)
	return err
}

func TestMetricsFollowTheRounds(t *testing.T) {
	step := &statusStep{status: client.PresenceStatus{Availability: "Available", Activity: "Available"}}
	f := newMetricsFixture(t, step)
	step.policy = f.runner.Policy
	f.runner.round(context.Background())
	values, _ := f.collect(t)
	if values["presence.state"][CategoryOnline] != 1 || values["presence.state"][CategoryAway] != 0 {
		t.Fatalf("state: %v", values["presence.state"])
	}
	if values["presence.ticks"][ResultOK] != 1 || values["presence.tick.duration"]["round"] != 1 {
		t.Fatalf("ticks: %v %v", values["presence.ticks"], values["presence.tick.duration"])
	}
	if values["presence.working.hours"][""] != 1 || values["presence.last.success"][""] != f.now.Unix() || values["presence.state.since"][""] != f.now.Unix() {
		t.Fatalf("gauges: %v", values)
	}
	if values["presence.transitions"][CategoryOnline] != 0 {
		t.Fatal("the first observation is not a transition")
	}

	step.status = client.PresenceStatus{Availability: "Away", Activity: "Away"}
	f.runner.round(context.Background())
	step.err = errors.New("HTTP 500")
	f.runner.round(context.Background())
	step.err = &client.AuthError{Reason: "revoked"}
	f.runner.round(context.Background())
	values, series := f.collect(t)
	if values["presence.transitions"][CategoryAway] != 1 {
		t.Fatalf("transitions: %v", values["presence.transitions"])
	}
	ticks := values["presence.ticks"]
	if ticks[ResultOK] != 2 || ticks[ResultFailure] != 1 || ticks[ResultAuthError] != 1 {
		t.Fatalf("ticks: %v", ticks)
	}
	if values["presence.consecutive.failures"][""] != 1 || values["presence.health.problem"][ProblemAuthExpired] != 1 {
		t.Fatalf("failures/problem: %v %v", values["presence.consecutive.failures"], values["presence.health.problem"])
	}
	if series > 52 {
		t.Fatalf("%d series is over the 52 the homelab counts on", series)
	}
}

func TestMetricUnitsGiveThePrometheusNamesTheDashboardQueries(t *testing.T) {
	f := newMetricsFixture(t, &statusStep{})
	f.runner.Metrics.Tick(ResultOK, time.Second)
	f.runner.Metrics.Transition(CategoryAway)
	var data metricdata.ResourceMetrics
	if err := f.reader.Collect(context.Background(), &data); err != nil {
		t.Fatal(err)
	}
	units := map[string]string{}
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			units[m.Name] = m.Unit
		}
	}
	for name, want := range map[string]string{
		"presence.state.since":          "s",
		"presence.last.success":         "s",
		"presence.tick.duration":        "s",
		"presence.consecutive.failures": "{failure}",
		"presence.ticks":                "{tick}",
		"presence.transitions":          "{transition}",
		"presence.working.hours":        "{1}",
	} {
		if got, ok := units[name]; !ok || got != want {
			t.Errorf("%s unit = %q (present %v), want %q", name, got, ok, want)
		}
	}
}

func TestMetricsAreNilSafeWithoutTelemetry(t *testing.T) {
	var metrics *Metrics
	metrics.Transition(CategoryAway)
	metrics.Tick(ResultOK, time.Second)
}
