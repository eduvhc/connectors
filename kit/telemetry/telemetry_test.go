package telemetry_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/eduvhc/connectors/kit/telemetry"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func TestEnabledNeedsAnEndpointAndHonoursDisabled(t *testing.T) {
	env := map[string]string{}
	get := func(key string) string { return env[key] }
	if telemetry.Enabled(get) {
		t.Fatal("no endpoint must mean disabled")
	}
	env["OTEL_EXPORTER_OTLP_ENDPOINT"] = "http://otel:4318"
	if !telemetry.Enabled(get) {
		t.Fatal("an endpoint must enable")
	}
	env["OTEL_SDK_DISABLED"] = "true"
	if telemetry.Enabled(get) {
		t.Fatal("OTEL_SDK_DISABLED must win")
	}
	delete(env, "OTEL_SDK_DISABLED")
	delete(env, "OTEL_EXPORTER_OTLP_ENDPOINT")
	env["OTEL_EXPORTER_OTLP_METRICS_ENDPOINT"] = "http://otel:4318/v1/metrics"
	if !telemetry.Enabled(get) {
		t.Fatal("a signal endpoint must enable")
	}
}

func TestStartWithoutEndpointIsASafeNoop(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", "")
	started, err := telemetry.Start(context.Background(), telemetry.Options{Name: "demo"})
	if err != nil || started != nil {
		t.Fatalf("Start = %v, %v", started, err)
	}
	counter, err := started.Meter("demo").Int64Counter("demo.count")
	if err != nil {
		t.Fatal(err)
	}
	counter.Add(context.Background(), 1)
	_, span := started.Tracer("demo").Start(context.Background(), "work")
	span.End()
	if err := started.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestStartExportsMetricsToTheEndpoint(t *testing.T) {
	var metricPosts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/metrics" {
			metricPosts.Add(1)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", server.URL)
	t.Setenv("OTEL_SDK_DISABLED", "")
	started, err := telemetry.Start(context.Background(), telemetry.Options{Name: "demo", Version: "1.0.0"})
	if err != nil || started == nil {
		t.Fatalf("Start = %v, %v", started, err)
	}
	counter, _ := started.Meter("demo").Int64Counter("demo.count")
	counter.Add(context.Background(), 3)
	if err := started.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	if metricPosts.Load() == 0 {
		t.Fatal("shutdown must flush metrics to /v1/metrics")
	}
}

func collect(t *testing.T, reader *sdkmetric.ManualReader) map[string]int64 {
	t.Helper()
	var data metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &data); err != nil {
		t.Fatal(err)
	}
	got := map[string]int64{}
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			gauge, ok := m.Data.(metricdata.Gauge[int64])
			if !ok {
				continue
			}
			for _, point := range gauge.DataPoints {
				value, _ := point.Attributes.Value("category")
				got[value.AsString()] = point.Value
			}
		}
	}
	return got
}

func TestEnumReportsOneForTheCurrentValueAndZeroForTheRest(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	meter := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)).Meter("demo")
	current := "away"
	if err := telemetry.Enum(meter, "demo.state", "category", []string{"online", "away", "offline"}, func() string { return current }); err != nil {
		t.Fatal(err)
	}
	got := collect(t, reader)
	if len(got) != 3 || got["away"] != 1 || got["online"] != 0 || got["offline"] != 0 {
		t.Fatalf("first collect: %v", got)
	}
	current = "online"
	got = collect(t, reader)
	if got["online"] != 1 || got["away"] != 0 {
		t.Fatalf("second collect: %v", got)
	}
	current = "unknown"
	got = collect(t, reader)
	if len(got) != 3 || got["online"] != 0 || got["away"] != 0 || got["offline"] != 0 {
		t.Fatalf("an unknown value must not add a series: %v", got)
	}
}

func TestEnumNeedsValues(t *testing.T) {
	meter := sdkmetric.NewMeterProvider().Meter("demo")
	if err := telemetry.Enum(meter, "demo.state", "category", nil, func() string { return "" }); err != telemetry.ErrNoValues {
		t.Fatalf("err = %v", err)
	}
}

func TestDisabledOnlyForTrue(t *testing.T) {
	env := map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://otel:4318"}
	get := func(key string) string { return env[key] }
	for value, enabled := range map[string]bool{"TRUE": false, "True": false, "true": false, "1": true, "yes": true, "false": true, "": true} {
		env["OTEL_SDK_DISABLED"] = value
		if telemetry.Enabled(get) != enabled {
			t.Fatalf("OTEL_SDK_DISABLED=%q enabled = %v", value, !enabled)
		}
	}
}

func TestStartRejectsUnsupportedProtocol(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
	t.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", "grpc")
	if _, err := telemetry.Start(context.Background(), telemetry.Options{Name: "demo"}); err == nil {
		t.Fatal("grpc protocol accepted")
	}
}

func TestEnumDoesNotMutateCallerOptions(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	meter := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)).Meter("demo")
	options := make([]metric.Int64ObservableGaugeOption, 0, 4)
	options = append(options, metric.WithDescription("state"))
	if err := telemetry.Enum(meter, "demo.state", "state", []string{"a"}, func() string { return "a" }, options...); err != nil {
		t.Fatal(err)
	}
	if err := telemetry.Enum(meter, "demo.other", "state", []string{"a"}, func() string { return "a" }, options...); err != nil {
		t.Fatal(err)
	}
	if got := options[:2][1]; got != nil {
		t.Fatalf("caller backing array was written: %v", got)
	}
}
