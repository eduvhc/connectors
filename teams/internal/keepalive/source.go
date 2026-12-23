package keepalive

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	overrideFile         = "presence-schedule.json"
	EventScheduleChanged = "schedule.changed"
	EventScheduleReset   = "schedule.reset"
	EventScheduleIgnored = "schedule.ignored"
	sourceOverride       = "override"
	sourceDefault        = "default"
	notWorkingDay        = "not a working day"
)

type InvalidError struct {
	Message string
}

func (e *InvalidError) Error() string { return e.Message }

type ScheduleSource interface {
	Current(now time.Time) Schedule
}

type View struct {
	Active  Info   `json:"active"`
	Source  string `json:"source"`
	Through string `json:"through,omitempty"`
	Default Info   `json:"default"`
	Today   string `json:"today"`
	Working bool   `json:"workingNow"`
	Health  string `json:"health"`
	Healthy bool   `json:"healthy"`
}

type Source struct {
	Default Schedule
	Store   *Store
	Events  *Events

	mu      sync.Mutex
	ignored string
}

func NewSource(defaults Schedule, store *Store, events *Events) *Source {
	return &Source{Default: defaults, Store: store, Events: events}
}

func (s *Source) overridePath() string {
	return filepath.Join(s.Store.dir, overrideFile)
}

func (s *Source) active(now time.Time) (override, Schedule, bool) {
	data, err := os.ReadFile(s.overridePath())
	if err != nil {
		s.report("", now)
		return override{}, Schedule{}, false
	}
	var stored override
	if err := json.Unmarshal(data, &stored); err != nil {
		s.report("it is not valid JSON", now)
		return override{}, Schedule{}, false
	}
	if stored.expired(now) {
		s.report("", now)
		return override{}, Schedule{}, false
	}
	schedule, err := stored.Schedule()
	if err != nil {
		s.report(err.Error(), now)
		return override{}, Schedule{}, false
	}
	s.report("", now)
	return stored, schedule, true
}

func (s *Source) report(reason string, now time.Time) {
	if reason == s.ignored {
		return
	}
	s.ignored = reason
	if reason != "" {
		s.record(Event{Type: EventScheduleIgnored, Text: "ignoring " + overrideFile + ": " + reason}, now)
	}
}

func (s *Source) current(now time.Time) Schedule {
	if _, schedule, ok := s.active(now); ok {
		return schedule
	}
	return s.Default
}

func (s *Source) Current(now time.Time) Schedule {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current(now)
}

func (s *Source) Describe(now time.Time) View {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.describe(now)
}

func (s *Source) describe(now time.Time) View {
	view := View{Default: s.Default.Info(), Source: sourceDefault}
	schedule := s.Default
	if stored, active, ok := s.active(now); ok {
		view.Source, view.Through, schedule = sourceOverride, stored.Through, active
	}
	view.Active = schedule.Info()
	view.Today = notWorkingDay
	if schedule.WorkingDay(now) {
		view.Today = schedule.Hours(now)
	}
	view.Working = schedule.Inside(now)
	view.Health, view.Healthy = Health(s.Store.Load(), schedule, now)
	return view
}

func (s *Source) Set(request Request, now time.Time) (View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next, through, err := apply(s.current(now), request, now)
	if err != nil {
		return View{}, &InvalidError{Message: err.Error()}
	}
	if err := s.write(newOverride(next, through, now)); err != nil {
		return View{}, err
	}
	s.ignored = ""
	s.record(Event{Type: EventScheduleChanged, Text: describeChange(next.Info())}, now)
	return s.describe(now), nil
}

func (s *Source) Reset(now time.Time) (View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.Remove(s.overridePath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return View{}, err
	}
	s.ignored = ""
	s.record(Event{Type: EventScheduleReset, Text: "working hours back to the defaults"}, now)
	return s.describe(now), nil
}

func (s *Source) record(event Event, now time.Time) {
	if s.Events != nil {
		s.Events.Record(event, now)
	}
}

func (s *Source) write(stored override) error {
	if err := os.MkdirAll(s.Store.dir, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(stored)
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(s.Store.dir, overrideFile+".*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), s.overridePath())
}

func describeChange(info Info) string {
	return fmt.Sprintf("working hours set to %s-%s on days %v with up to %d minutes of slack", info.From, info.Until, info.Days, info.SlackMinutes)
}
