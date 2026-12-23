package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/eduvhc/connectors/teams/client"
)

func TestSyncStopsAtTheNewestKnownMessage(t *testing.T) {
	source := &fakeSource{messages: map[string]client.MessageResult{
		"conv1": {Messages: []client.Message{{ID: "m9"}}},
	}}
	store := newFakeStore()
	store.syncStates["conv1"] = SyncState{ConversationID: "conv1", NewestMessageID: "m5"}
	if _, err := NewService(source, store).Sync(context.Background(), SyncOptions{ConversationID: "conv1"}); err != nil {
		t.Fatal(err)
	}
	if len(source.queryCalls) != 1 || source.queryCalls[0].StopAtID != "m5" {
		t.Fatalf("queries = %+v", source.queryCalls)
	}
}

func TestSyncPrunesOldRowsWhenRetentionIsSet(t *testing.T) {
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	store := newFakeStore()
	store.pruneReport = PruneReport{Messages: 4}
	service := NewService(&fakeSource{}, store)
	service.now = func() time.Time { return now }
	report, err := service.Sync(context.Background(), SyncOptions{ConversationID: "conv1", Retention: 90 * 24 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if want := now.Add(-90 * 24 * time.Hour); !store.pruneBefore.Equal(want) {
		t.Fatalf("prune before = %v, want %v", store.pruneBefore, want)
	}
	if report.Pruned == nil || report.Pruned.Messages != 4 {
		t.Fatalf("report = %+v", report)
	}
}

func TestSyncWithoutRetentionKeepsEverything(t *testing.T) {
	store := newFakeStore()
	if _, err := NewService(&fakeSource{}, store).Sync(context.Background(), SyncOptions{ConversationID: "conv1"}); err != nil {
		t.Fatal(err)
	}
	if store.pruneCalls != 0 {
		t.Fatal("pruned without retention")
	}
}

func TestPruneFailureIsAWarning(t *testing.T) {
	store := newFakeStore()
	store.pruneErr = errors.New("disk full")
	report, err := NewService(&fakeSource{}, store).Sync(context.Background(), SyncOptions{ConversationID: "conv1", Retention: time.Hour})
	if err != nil || len(report.Warnings) != 1 {
		t.Fatalf("report = %+v, err = %v", report, err)
	}
}

func TestRetentionFromEnvironment(t *testing.T) {
	cases := map[string]struct {
		value string
		want  time.Duration
		bad   bool
	}{
		"default":  {"", 90 * 24 * time.Hour, false},
		"custom":   {"30", 30 * 24 * time.Hour, false},
		"forever":  {"0", 0, false},
		"negative": {"-1", 0, true},
		"text":     {"soon", 0, true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv(RetentionEnv, tc.value)
			got, err := RetentionFromEnv()
			if (err != nil) != tc.bad || got != tc.want {
				t.Fatalf("got %v, err %v", got, err)
			}
		})
	}
}
