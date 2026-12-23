package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestTelemetryDisabledWithoutEndpoint(t *testing.T) {
	for _, key := range []string{"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "OTEL_EXPORTER_OTLP_METRICS_ENDPOINT"} {
		t.Setenv(key, "")
	}
	telemetry, err := InitTelemetry(context.Background(), TelemetryOptions{ServiceVersion: "test"})
	if err != nil || telemetry != nil {
		t.Fatalf("expected no-op telemetry, got %v %v", telemetry, err)
	}
}

func TestTelemetryExportsTracesAndMetrics(t *testing.T) {
	var mu sync.Mutex
	var paths []string
	collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer collector.Close()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", collector.URL)
	t.Setenv("OTEL_SDK_DISABLED", "")
	telemetry, err := InitTelemetry(context.Background(), TelemetryOptions{ServiceVersion: "test"})
	if err != nil || telemetry == nil {
		t.Fatalf("telemetry init failed: %v %v", telemetry, err)
	}
	m := newTestMicrosoft(t)
	m.setHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/conversations") {
			writeTestJSON(w, map[string]any{"conversations": []map[string]any{}})
			return
		}
		http.NotFound(w, r)
	}))
	cfg := testConfig(m)
	cfg.DataDir = t.TempDir()
	seedToken(t, cfg, TokenDocument{RefreshToken: "refresh-0", ClientID: DefaultClientID})
	if _, err := NewClient(cfg).Chats(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	if err := telemetry.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	seen := map[string]bool{}
	for _, path := range paths {
		seen[path] = true
	}
	if !seen["/v1/traces"] || !seen["/v1/metrics"] {
		t.Fatalf("expected traces and metrics exports, got %v", paths)
	}
}
