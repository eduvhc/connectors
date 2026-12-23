package telemetry

import (
	"context"
	"errors"
	"os"
	"strings"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
)

var endpointVariables = []string{
	"OTEL_EXPORTER_OTLP_ENDPOINT",
	"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT",
	"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT",
}

type Options struct {
	Name    string
	Version string
}

type Telemetry struct {
	meters   *sdkmetric.MeterProvider
	tracers  *sdktrace.TracerProvider
	shutdown []func(context.Context) error
}

func Enabled(getenv func(string) string) bool {
	if getenv == nil {
		getenv = os.Getenv
	}
	switch strings.ToLower(getenv("OTEL_SDK_DISABLED")) {
	case "1", "true", "yes", "on":
		return false
	}
	for _, name := range endpointVariables {
		if strings.TrimSpace(getenv(name)) != "" {
			return true
		}
	}
	return false
}

func Start(ctx context.Context, options Options) (*Telemetry, error) {
	if !Enabled(nil) {
		return nil, nil
	}
	name := options.Name
	if name == "" {
		name = "unknown"
	}
	res, err := resource.New(ctx,
		resource.WithAttributes(
			attribute.String("service.name", name),
			attribute.String("service.version", options.Version),
		),
		resource.WithFromEnv(),
		resource.WithTelemetrySDK(),
	)
	if err != nil {
		return nil, err
	}
	traceExporter, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, err
	}
	metricExporter, err := otlpmetrichttp.New(ctx)
	if err != nil {
		return nil, errors.Join(err, traceExporter.Shutdown(ctx))
	}
	tracers := sdktrace.NewTracerProvider(sdktrace.WithBatcher(traceExporter), sdktrace.WithResource(res))
	meters := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExporter)),
		sdkmetric.WithResource(res),
	)
	otel.SetTracerProvider(tracers)
	otel.SetMeterProvider(meters)
	return &Telemetry{meters: meters, tracers: tracers}, nil
}

func (t *Telemetry) Meter(name string) metric.Meter {
	if t == nil {
		return metricnoop.NewMeterProvider().Meter(name)
	}
	return t.meters.Meter(name)
}

func (t *Telemetry) Tracer(name string) trace.Tracer {
	if t == nil {
		return tracenoop.NewTracerProvider().Tracer(name)
	}
	return t.tracers.Tracer(name)
}

func (t *Telemetry) Shutdown(ctx context.Context) error {
	if t == nil {
		return nil
	}
	return errors.Join(t.meters.Shutdown(ctx), t.tracers.Shutdown(ctx))
}
