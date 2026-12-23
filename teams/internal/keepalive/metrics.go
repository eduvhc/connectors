package keepalive

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/eduvhc/connectors/kit/telemetry"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

const MeterName = "github.com/eduvhc/tms/presence"

var (
	categories = []string{CategoryOnline, CategoryAway, CategoryOutOfOffice, CategoryOffline}
	problems   = []string{ProblemAuthExpired, ProblemStuckAway, ProblemLateAvailable}
)

const (
	ResultOK        = "ok"
	ResultFailure   = "failure"
	ResultAuthError = "auth_error"
)

type Metrics struct {
	transitions metric.Int64Counter
	ticks       metric.Int64Counter
	duration    metric.Float64Histogram
}

type snapshot struct {
	state State
	at    time.Time
}

type Gauges struct {
	latest   atomic.Pointer[snapshot]
	schedule ScheduleSource
	now      func() time.Time
}

func NewMetrics(meter metric.Meter, schedule ScheduleSource, now func() time.Time) (*Metrics, *Gauges, error) {
	gauges := &Gauges{schedule: schedule, now: now}
	if gauges.now == nil {
		gauges.now = time.Now
	}
	if err := gauges.register(meter); err != nil {
		return nil, nil, err
	}
	transitions, err := meter.Int64Counter("presence.transitions",
		metric.WithDescription("Changes of what colleagues see"), metric.WithUnit("{transition}"))
	if err != nil {
		return nil, nil, err
	}
	ticks, err := meter.Int64Counter("presence.ticks",
		metric.WithDescription("Rounds of the presence loop"), metric.WithUnit("{tick}"))
	if err != nil {
		return nil, nil, err
	}
	duration, err := meter.Float64Histogram("presence.tick.duration",
		metric.WithDescription("Seconds a presence round took"),
		metric.WithUnit("s"),
		metric.WithExplicitBucketBoundaries(0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10))
	if err != nil {
		return nil, nil, err
	}
	return &Metrics{transitions: transitions, ticks: ticks, duration: duration}, gauges, nil
}

func (g *Gauges) Publish(state State, now time.Time) {
	g.latest.Store(&snapshot{state: state, at: now})
}

func (g *Gauges) state() State {
	if latest := g.latest.Load(); latest != nil {
		return latest.state
	}
	return State{}
}

func (g *Gauges) register(meter metric.Meter) error {
	if err := telemetry.Enum(meter, "presence.state", "category", categories, func() string { return g.state().Category },
		metric.WithDescription("1 for what colleagues see, 0 for the others")); err != nil {
		return err
	}
	if err := telemetry.Enum(meter, "presence.health.problem", "reason", problems, func() string {
		now := g.now()
		reason, _, _ := check(g.state(), g.schedule.Current(now), now)
		return reason
	}, metric.WithDescription("1 while presence health would report the problem")); err != nil {
		return err
	}
	for _, gauge := range []struct {
		name string
		unit string
		read func(State) int64
	}{
		{"presence.state.since", "s", func(s State) int64 { return s.CategorySince }},
		{"presence.consecutive.failures", "{failure}", func(s State) int64 { return int64(s.Failures) }},
		{"presence.last.success", "s", func(s State) int64 { return s.LastSuccess }},
	} {
		read := gauge.read
		if _, err := meter.Int64ObservableGauge(gauge.name, metric.WithUnit(gauge.unit), metric.WithInt64Callback(
			func(_ context.Context, observer metric.Int64Observer) error {
				observer.Observe(read(g.state()))
				return nil
			})); err != nil {
			return err
		}
	}
	_, err := meter.Int64ObservableGauge("presence.working.hours",
		metric.WithDescription("1 inside today's working hours, 0 outside"), metric.WithUnit("{1}"), metric.WithInt64Callback(
			func(_ context.Context, observer metric.Int64Observer) error {
				now := g.now()
				if g.schedule.Current(now).Inside(now) {
					observer.Observe(1)
				} else {
					observer.Observe(0)
				}
				return nil
			}))
	return err
}

func (m *Metrics) Transition(to string) {
	if m != nil {
		m.transitions.Add(context.Background(), 1, metric.WithAttributes(attribute.String("to", to)))
	}
}

func (m *Metrics) Tick(result string, elapsed time.Duration) {
	if m == nil {
		return
	}
	m.ticks.Add(context.Background(), 1, metric.WithAttributes(attribute.String("result", result)))
	m.duration.Record(context.Background(), elapsed.Seconds(), metric.WithAttributes(attribute.String("operation", "round")))
}
