package client

import (
	"testing"
	"time"
)

func TestDefaultConfigReadsTuningEnvironment(t *testing.T) {
	t.Setenv("TMS_REQUEST_DELAY", "250ms")
	t.Setenv("TMS_REQUEST_JITTER", "100ms")
	t.Setenv("TMS_DEBUG_HTTP", "true")
	cfg := DefaultConfig()
	if cfg.RequestDelay != 250*time.Millisecond || cfg.RequestJitter != 100*time.Millisecond || !cfg.DebugHTTP {
		t.Fatalf("tuning environment not read: delay=%v jitter=%v debug=%v", cfg.RequestDelay, cfg.RequestJitter, cfg.DebugHTTP)
	}
	session := NewSession(Config{DataDir: t.TempDir()})
	if session.cfg.RequestDelay != 250*time.Millisecond || session.cfg.RequestJitter != 100*time.Millisecond || !session.cfg.DebugHTTP {
		t.Fatalf("custom config did not inherit tuning: %+v", session.cfg)
	}
}
