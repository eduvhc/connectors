package keepalive

import (
	"fmt"
	"time"
)

const (
	maxFailures     = 3
	staleAfter      = 6 * time.Minute
	lateMinutes     = 30
	healthTimeFmt   = "2006-01-02 15:04:05"
	healthyTemplate = "Teams shows you %s"
)

const (
	ProblemAuthExpired   = "auth_expired"
	ProblemStuckAway     = "stuck_away"
	ProblemLateAvailable = "late_available"
)

func Health(state State, schedule Schedule, now time.Time) (string, bool) {
	_, message, healthy := check(state, schedule, now)
	return message, healthy
}

func check(state State, schedule Schedule, now time.Time) (string, string, bool) {
	if state.Auth != nil {
		return ProblemAuthExpired, "Teams is signed out: " + state.Auth.Reason, false
	}
	if state.Failures >= maxFailures {
		return "", fmt.Sprintf("Teams presence API has failed %d times in a row: %s", state.Failures, state.LastError), false
	}
	if state.LastSuccess == 0 || now.Sub(time.Unix(state.LastSuccess, 0)) > staleAfter {
		when := "never"
		if state.LastSuccess != 0 {
			when = time.Unix(state.LastSuccess, 0).In(now.Location()).Format(healthTimeFmt)
		}
		return "", "Teams presence service has not completed a round since " + when, false
	}
	if state.OutOfOffice {
		return "", "Teams shows Out of office: the working-hours schedule is paused", true
	}
	if schedule.Inside(now) && state.AppearAway != "" {
		return ProblemStuckAway, fmt.Sprintf("Working hours began but the Appear away set at %s is still active: reset it in Teams", state.AppearAway), false
	}
	if normalize(shownPair(state)) == "available" {
		if late, when, ok := schedule.SinceEnd(now); ok && late >= lateMinutes {
			return ProblemLateAvailable, fmt.Sprintf("Teams still shows you Available %d minutes after the working hours ended (%s): another device keeps you active or the status is not updating", late, when), false
		}
	}
	category := state.Category
	if category == "" {
		category = "unknown"
	}
	return "", fmt.Sprintf(healthyTemplate, category), true
}

func shownPair(state State) string {
	if state.Activity != "" {
		return state.Activity
	}
	return state.Availability
}
