package keepalive

import (
	"context"
	"testing"
	"time"

	"github.com/eduvhc/connectors/teams/client"
)

func TestPolicyHeartbeatsAvailableInHoursAndAwayAfter(t *testing.T) {
	policy := newPolicy(t, &State{})
	action, _ := policy.Decide(context.Background(), available(), at("2026-12-23", 10, 0))
	if action.Heartbeat == nil || action.Heartbeat.Availability != "Available" || action.Preferred != nil {
		t.Fatalf("in hours: %+v", action)
	}
	action, _ = policy.Decide(context.Background(), available(), at("2026-12-23", 19, 0))
	if action.Heartbeat.Availability != "Away" || action.Preferred == nil || action.Preferred.Availability != "Away" {
		t.Fatalf("after hours: %+v", action)
	}
}

func TestPolicySetsAppearAwayOnceAndOnlyAfterCommit(t *testing.T) {
	state := &State{}
	policy := newPolicy(t, state)
	now := at("2026-12-23", 19, 0)
	policy.Decide(context.Background(), available(), now)
	if state.AppearAway != "" {
		t.Fatal("AppearAway must wait for a successful round")
	}
	policy.Commit(now)
	if state.AppearAway == "" {
		t.Fatal("AppearAway not recorded after commit")
	}
	action, _ := policy.Decide(context.Background(), available(), now.Add(time.Minute))
	if action.Preferred != nil {
		t.Fatal("Appear away must be set only once")
	}
}

func TestPolicyLeavesBusyAlone(t *testing.T) {
	policy := newPolicy(t, &State{})
	busy := client.PresenceStatus{Availability: "Busy", Activity: "InACall"}
	action, _ := policy.Decide(context.Background(), busy, at("2026-12-23", 19, 0))
	if action.Preferred != nil {
		t.Fatal("must not override a call")
	}
}

func TestPolicyClearsForcedAwayAtStartOfDay(t *testing.T) {
	state := &State{AppearAway: "yesterday", StartedDay: "2026-12-22"}
	policy := newPolicy(t, state)
	current := available()
	current.Forced = &client.PresenceOverride{Availability: "Away"}
	now := at("2026-12-23", 9, 0)
	action, _ := policy.Decide(context.Background(), current, now)
	if !action.ClearPreferred {
		t.Fatal("forced Away must be cleared")
	}
	if state.StartedDay != "2026-12-22" {
		t.Fatal("day must not start before the clear succeeds")
	}
	policy.Commit(now)
	if state.StartedDay != "2026-12-23" || state.AppearAway != "" {
		t.Fatalf("state after start: %+v", state)
	}
	action, _ = policy.Decide(context.Background(), current, now.Add(time.Minute))
	if action.ClearPreferred {
		t.Fatal("clear must run once per day")
	}
}

func TestPolicyLeavesOtherPreferredStatusesAlone(t *testing.T) {
	state := &State{AppearAway: "yesterday"}
	policy := newPolicy(t, state)
	current := available()
	current.Forced = &client.PresenceOverride{Availability: "DoNotDisturb"}
	action, _ := policy.Decide(context.Background(), current, at("2026-12-23", 9, 0))
	if action.ClearPreferred {
		t.Fatal("only a forced Away is cleared")
	}
}

func TestPolicyPausesOutOfOffice(t *testing.T) {
	state := &State{}
	policy := newPolicy(t, state)
	now := at("2026-12-23", 10, 0)
	action, _ := policy.Decide(context.Background(), client.PresenceStatus{Availability: "Away", OutOfOffice: true}, now)
	if action.Heartbeat != nil || action.Preferred != nil || action.ClearPreferred {
		t.Fatalf("out of office must do nothing: %+v", action)
	}
	policy.Commit(now)
	if !state.OutOfOffice || state.Category != CategoryOutOfOffice {
		t.Fatalf("state: %+v", state)
	}
}

func TestCategory(t *testing.T) {
	for _, test := range []struct {
		status client.PresenceStatus
		want   string
	}{
		{client.PresenceStatus{Availability: "Available", Activity: "Available"}, CategoryOnline},
		{client.PresenceStatus{Availability: "Busy", Activity: "InACall"}, CategoryOnline},
		{client.PresenceStatus{Availability: "Away", Activity: "Away"}, CategoryAway},
		{client.PresenceStatus{Availability: "BeRightBack"}, CategoryAway},
		{client.PresenceStatus{Availability: "Offline", Activity: "OffWork"}, CategoryOffline},
		{client.PresenceStatus{OutOfOffice: true}, CategoryOutOfOffice},
		{client.PresenceStatus{}, ""},
	} {
		if got := Category(test.status); got != test.want {
			t.Errorf("%+v = %q, want %q", test.status, got, test.want)
		}
	}
}
