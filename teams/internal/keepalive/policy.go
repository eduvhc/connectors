package keepalive

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/eduvhc/connectors/teams/client"
)

const (
	CategoryOnline      = "online"
	CategoryAway        = "away"
	CategoryOutOfOffice = "out_of_office"
	CategoryOffline     = "offline"
)

var nonAlpha = regexp.MustCompile(`[^a-z]`)

func normalize(value string) string {
	return nonAlpha.ReplaceAllString(strings.ToLower(value), "")
}

func Category(status client.PresenceStatus) string {
	if status.OutOfOffice {
		return CategoryOutOfOffice
	}
	fields := []string{normalize(status.Availability), normalize(status.Activity)}
	for _, field := range fields {
		if strings.Contains(field, "offline") || strings.Contains(field, "offwork") {
			return CategoryOffline
		}
	}
	for _, field := range fields {
		if strings.Contains(field, "away") || strings.Contains(field, "berightback") {
			return CategoryAway
		}
	}
	if status.Availability != "" || status.Activity != "" {
		return CategoryOnline
	}
	return ""
}

func shown(status client.PresenceStatus) string {
	if status.Activity != "" {
		return normalize(status.Activity)
	}
	return normalize(status.Availability)
}

func canAppearAway(status client.PresenceStatus) bool {
	if status.OutOfOffice {
		return false
	}
	value := shown(status)
	return value == "available" || value == "away"
}

type Policy struct {
	Schedule ScheduleSource
	State    *State
	Events   *Events
	Metrics  *Metrics

	commit func(time.Time)
}

func (p *Policy) Decide(_ context.Context, current client.PresenceStatus, now time.Time) (client.PresenceAction, error) {
	p.commit = nil
	p.observe(current, now)
	if current.OutOfOffice {
		p.commit = p.pauseForOutOfOffice
		return client.PresenceAction{}, nil
	}
	today := now.Format(dateLayout)
	if !p.Schedule.Current(now).Inside(now) {
		return p.afterHours(current), nil
	}
	action := client.PresenceAction{Heartbeat: &client.PresenceState{Availability: client.PresenceAvailable, Activity: client.ActivityAvailable}}
	if p.State.StartedDay != today || p.State.AppearAway != "" {
		forcedAway := current.Forced != nil && strings.EqualFold(current.Forced.Availability, client.PresenceAway)
		action.ClearPreferred = forcedAway
		p.commit = func(at time.Time) { p.startDay(today, forcedAway, current, at) }
	}
	return action, nil
}

func (p *Policy) afterHours(current client.PresenceStatus) client.PresenceAction {
	action := client.PresenceAction{Heartbeat: &client.PresenceState{Availability: client.PresenceAway, Activity: client.ActivityAway}}
	if p.State.AppearAway == "" && canAppearAway(current) {
		action.Preferred = &client.PresenceState{Availability: client.PresenceAway}
		p.commit = func(at time.Time) {
			p.State.AppearAway = at.Format(time.RFC3339)
			p.Events.Record(Event{Type: EventHoursEnded, Text: "outside working hours: set Appear away"}, at)
		}
	}
	return action
}

func (p *Policy) startDay(today string, forcedAway bool, current client.PresenceStatus, at time.Time) {
	text := "working hours began"
	switch {
	case forcedAway:
		text += ": reset the Appear away status"
	case p.State.AppearAway != "" && current.Forced != nil && current.Forced.Availability != "":
		text += ": left the status set to " + current.Forced.Availability + " alone"
	case p.State.AppearAway != "":
		text += ": no Appear away was active"
	}
	p.State.StartedDay = today
	p.State.AppearAway = ""
	p.Events.Record(Event{Type: EventHoursStarted, Text: text}, at)
}

func (p *Policy) pauseForOutOfOffice(at time.Time) {
	if !p.State.OutOfOffice {
		p.Events.Record(Event{Type: EventOutOfOfficePause, Text: "out of office: pausing the working-hours schedule"}, at)
	}
}

func (p *Policy) observe(current client.PresenceStatus, now time.Time) {
	category := Category(current)
	p.State.Availability = current.Availability
	p.State.Activity = current.Activity
	if category == "" || category == p.State.Category {
		if category != "" && p.State.CategorySince == 0 {
			p.State.CategorySince = now.Unix()
		}
		return
	}
	previous := p.State.Category
	p.State.Category = category
	p.State.CategorySince = now.Unix()
	text := "Teams: " + category
	if previous != "" {
		text += " (was " + previous + ")"
	}
	p.Events.Record(Event{Type: EventPresenceChanged, Text: text, Previous: previous, Current: category}, now)
	if previous != "" {
		p.Metrics.Transition(category)
	}
}

func (p *Policy) Commit(now time.Time) {
	if p.commit != nil {
		p.commit(now)
		p.commit = nil
	}
	p.State.OutOfOffice = p.State.Category == CategoryOutOfOffice
}
