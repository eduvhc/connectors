package keepalive

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	overrideFile         = "presence-schedule.json"
	EventScheduleChanged = "schedule.changed"
	EventScheduleReset   = "schedule.reset"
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
}

func (s *Source) overridePath() string {
	return filepath.Join(s.Store.dir, overrideFile)
}

func (s *Source) active(now time.Time) (Override, Schedule, bool) {
	data, err := os.ReadFile(s.overridePath())
	if err != nil {
		return Override{}, Schedule{}, false
	}
	var override Override
	if json.Unmarshal(data, &override) != nil || override.Expired(now) {
		return Override{}, Schedule{}, false
	}
	schedule, err := override.Schedule()
	return override, schedule, err == nil
}

func (s *Source) Current(now time.Time) Schedule {
	if _, schedule, ok := s.active(now); ok {
		return schedule
	}
	return s.Default
}

func (s *Source) Describe(now time.Time) View {
	view := View{Default: s.Default.Info(), Source: sourceDefault}
	schedule := s.Default
	if override, active, ok := s.active(now); ok {
		view.Source, view.Through, schedule = sourceOverride, override.Through, active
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
	next, through, err := Apply(s.Current(now), request, now)
	if err != nil {
		return View{}, &InvalidError{Message: err.Error()}
	}
	if err := s.write(NewOverride(next, through, now)); err != nil {
		return View{}, err
	}
	info := next.Info()
	s.record(Event{Type: EventScheduleChanged, Text: describeChange(info)}, now)
	return s.Describe(now), nil
}

func (s *Source) Reset(now time.Time) (View, error) {
	if err := os.Remove(s.overridePath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return View{}, err
	}
	s.record(Event{Type: EventScheduleReset, Text: "working hours back to the defaults"}, now)
	return s.Describe(now), nil
}

func (s *Source) record(event Event, now time.Time) {
	if s.Events != nil {
		s.Events.Record(event, now)
	}
}

func (s *Source) write(override Override) error {
	if err := os.MkdirAll(s.Store.dir, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(override)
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
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), s.overridePath())
}

func describeChange(info Info) string {
	return fmt.Sprintf("working hours set to %s-%s on days %v with up to %d minutes of slack", info.From, info.Until, info.Days, info.SlackMinutes)
}
