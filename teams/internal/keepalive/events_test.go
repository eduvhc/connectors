package keepalive

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEventsRotateAtTheSizeCapAndTailSpansBothFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), eventsFile)
	events := NewEvents(path, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	events.maxBytes = 300
	now := at("2026-12-23", 10, 0)
	for range 12 {
		events.Record(Event{Type: EventTickFailed, Text: "x"}, now)
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() > 300+200 {
		t.Fatalf("current file not capped: %v %v", info, err)
	}
	if _, err := os.Stat(path + ".1"); err != nil {
		t.Fatal("old file missing")
	}
	if _, err := os.Stat(path + ".2"); err == nil {
		t.Fatal("only one old file is kept")
	}
	if got := len(Tail(path, 12)); got != 12 && got < 5 {
		t.Fatalf("tail across rotation: %d", got)
	}
}

func TestEventsReportAWriteFailureOnce(t *testing.T) {
	var logs strings.Builder
	events := NewEvents(filepath.Join(t.TempDir(), "missing", eventsFile), slog.New(slog.NewJSONHandler(&logs, nil)))
	now := at("2026-12-23", 10, 0)
	events.Record(Event{Type: EventTickFailed, Text: "a"}, now)
	events.Record(Event{Type: EventTickFailed, Text: "b"}, now)
	if strings.Count(logs.String(), "events file") != 1 {
		t.Fatalf("one warning expected: %s", logs.String())
	}
}
