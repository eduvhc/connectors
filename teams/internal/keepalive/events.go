package keepalive

import (
	"encoding/json"
	"log/slog"
	"os"
	"strings"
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

type Events struct {
	path   string
	logger *slog.Logger
}

func NewEvents(path string, logger *slog.Logger) *Events {
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(os.Stdout, nil))
	}
	return &Events{path: path, logger: logger}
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
	file, err := os.OpenFile(e.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer file.Close()
	_, _ = file.Write(append(line, '\n'))
}

func Tail(path string, count int) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return nil
	}
	if count > 0 && len(lines) > count {
		lines = lines[len(lines)-count:]
	}
	return lines
}
