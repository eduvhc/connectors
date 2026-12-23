package keepalive

import (
	"encoding/json"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	EventPresenceChanged  = "presence.changed"
	EventAuthExpired      = "auth.expired"
	EventAuthRestored     = "auth.restored"
	EventTickFailed       = "tick.failed"
	EventHoursStarted     = "working_hours.started"
	EventHoursEnded       = "working_hours.ended"
	EventForcedFailed     = "forced_availability.failed"
	EventOutOfOfficePause = "out_of_office.paused"
	EventStateSaveFailed  = "state.save_failed"
)

type Event struct {
	Type     string `json:"type"`
	At       string `json:"at"`
	Text     string `json:"text"`
	Previous string `json:"previous,omitempty"`
	Current  string `json:"current,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

const (
	maxEventsBytes = 1 << 20
	oldSuffix      = ".1"
)

type Events struct {
	path     string
	logger   *slog.Logger
	maxBytes int64

	mu       sync.Mutex
	writeErr string
}

func NewEvents(path string, logger *slog.Logger) *Events {
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(os.Stdout, nil))
	}
	return &Events{path: path, logger: logger, maxBytes: maxEventsBytes}
}

func (e *Events) Record(event Event, now time.Time) {
	event.At = now.Format(time.RFC3339)
	attrs := []any{"text", event.Text}
	if event.Previous != "" {
		attrs = append(attrs, "previous", event.Previous)
	}
	if event.Current != "" {
		attrs = append(attrs, "current", event.Current)
	}
	if event.Reason != "" {
		attrs = append(attrs, "reason", event.Reason)
	}
	e.logger.Info(event.Type, attrs...)
	line, err := json.Marshal(event)
	if err != nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.reportWrite(e.append(append(line, '\n')))
}

func (e *Events) append(line []byte) error {
	if info, err := os.Stat(e.path); err == nil && info.Size()+int64(len(line)) > e.maxBytes {
		if err := os.Rename(e.path, e.path+oldSuffix); err != nil {
			return err
		}
	}
	file, err := os.OpenFile(e.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(line)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	return err
}

func (e *Events) reportWrite(err error) {
	switch {
	case err == nil:
		e.writeErr = ""
	case err.Error() != e.writeErr:
		e.writeErr = err.Error()
		e.logger.Warn("events file write failed", "path", e.path, "reason", e.writeErr)
	}
}

func Tail(path string, count int) []string {
	lines := readLines(path)
	if count > 0 && len(lines) < count {
		lines = append(readLines(path+oldSuffix), lines...)
	}
	if count > 0 && len(lines) > count {
		lines = lines[len(lines)-count:]
	}
	return lines
}

func readLines(path string) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return nil
	}
	return lines
}
