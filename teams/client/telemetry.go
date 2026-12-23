package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sync/atomic"
	"time"

	"github.com/eduvhc/connectors/kit/telemetry"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

const (
	instrumentationName = "github.com/eduvhc/connectors/teams"
	defaultServiceName  = "tms"
)

type TelemetryOptions struct {
	ServiceName    string
	ServiceVersion string
}

type Telemetry struct {
	shutdown func(context.Context) error
}

func (t *Telemetry) Shutdown(ctx context.Context) error {
	if t == nil || t.shutdown == nil {
		return nil
	}
	return t.shutdown(ctx)
}

func InitTelemetry(ctx context.Context, options TelemetryOptions) (*Telemetry, error) {
	name := options.ServiceName
	if name == "" {
		name = defaultServiceName
	}
	started, err := telemetry.Start(ctx, telemetry.Options{Name: name, Version: options.ServiceVersion})
	if err != nil || started == nil {
		return nil, err
	}
	activeTelemetry.Store(newSessionTelemetry())
	return &Telemetry{shutdown: func(ctx context.Context) error {
		activeTelemetry.Store(nil)
		return started.Shutdown(ctx)
	}}, nil
}

var activeTelemetry atomic.Pointer[sessionTelemetry]

func currentSessionTelemetry() *sessionTelemetry {
	return activeTelemetry.Load()
}

type sessionTelemetry struct {
	tracer   trace.Tracer
	requests metric.Int64Counter
	duration metric.Float64Histogram
}

func newSessionTelemetry() *sessionTelemetry {
	meter := otel.Meter(instrumentationName)
	requests, _ := meter.Int64Counter(
		"teams.client.requests",
		metric.WithDescription("HTTP requests made to Microsoft services"),
		metric.WithUnit("{request}"),
	)
	duration, _ := meter.Float64Histogram(
		"teams.client.request.duration",
		metric.WithDescription("Duration of HTTP requests to Microsoft services"),
		metric.WithUnit("s"),
		metric.WithExplicitBucketBoundaries(0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10),
	)
	return &sessionTelemetry{
		tracer:   otel.Tracer(instrumentationName),
		requests: requests,
		duration: duration,
	}
}

func hostOf(target string) string {
	parsed, err := url.Parse(target)
	if err != nil {
		return ""
	}
	return parsed.Hostname()
}

type requestSpan struct {
	span   trace.Span
	method string
	host   string
}

func (t *sessionTelemetry) startRequest(ctx context.Context, method, target string) (context.Context, *requestSpan) {
	info := &requestSpan{method: method, host: hostOf(target)}
	if t == nil || t.tracer == nil {
		return ctx, info
	}
	ctx, span := t.tracer.Start(ctx, "HTTP "+method)
	span.SetAttributes(
		attribute.String("http.request.method", method),
		attribute.String("server.address", info.host),
	)
	info.span = span
	return ctx, info
}

func (t *sessionTelemetry) finishRequest(ctx context.Context, info *requestSpan, status int, err error, elapsed time.Duration) {
	if info == nil {
		return
	}
	if info.span != nil {
		info.span.SetAttributes(attribute.Int("http.response.status_code", status))
		if err != nil {
			info.span.SetStatus(codes.Error, "request failed")
		} else if status >= http.StatusBadRequest {
			info.span.SetStatus(codes.Error, fmt.Sprintf("HTTP %d", status))
		}
		info.span.End()
	}
	if t == nil {
		return
	}
	base := attribute.NewSet(
		attribute.String("http.request.method", info.method),
		attribute.String("server.address", info.host),
	)
	if t.requests != nil {
		t.requests.Add(ctx, 1, metric.WithAttributeSet(attribute.NewSet(
			attribute.String("http.request.method", info.method),
			attribute.String("server.address", info.host),
			attribute.Int("http.response.status_code", status),
		)))
	}
	if t.duration != nil {
		t.duration.Record(ctx, elapsed.Seconds(), metric.WithAttributeSet(base))
	}
}
