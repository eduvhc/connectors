package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/eduvhc/connectors/teams/client"
)

func TestSyncAllConversationsStoresMessagesPeopleAndState(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	source := &fakeSource{
		conversations: []client.Conversation{
			{ID: "19:chat@thread.v2", Kind: client.ConversationKindChat, Topic: "Chat"},
			{ID: "19:channel@thread.tacv2", Kind: client.ConversationKindChannel, Topic: "Channel"},
			{ID: "48:notifications", Kind: client.ConversationKindOther, Topic: "Notifications"},
		},
		messages: map[string]client.MessageResult{
			"19:chat@thread.v2": {Messages: []client.Message{
				{ID: "m1", Sender: "8:orgid:b", SenderName: "Bo", Text: "one", Time: "2026-01-01T10:00:00Z"},
				{ID: "m2", Sender: "8:orgid:a", SenderName: "Ana", Text: "two", Time: "2026-01-01T11:00:00Z"},
			}},
			"19:channel@thread.tacv2": {Messages: []client.Message{
				{ID: "m3", Sender: "8:orgid:a", SenderName: "", Text: "three", Time: "2026-01-01T12:00:00Z"},
			}},
		},
	}
	store := newFakeStore()
	service := NewService(source, store)
	service.now = func() time.Time { return now }

	report, err := service.Sync(context.Background(), SyncOptions{ConversationLimit: 7, MessagesPerConversation: 11})
	if err != nil {
		t.Fatal(err)
	}
	if report.Conversations != 2 || report.Messages != 3 || report.People != 2 || len(report.Errors) != 0 {
		t.Fatalf("report = %+v", report)
	}
	if source.conversationLimit != 7 || source.conversationCalls != 1 {
		t.Fatalf("conversation source call = %d limit %d", source.conversationCalls, source.conversationLimit)
	}
	if len(source.queryCalls) != 2 || source.queryCalls[0].Limit != 11 || source.queryCalls[1].Limit != 11 {
		t.Fatalf("message queries = %+v", source.queryCalls)
	}
	if _, exists := store.conversations["48:notifications"]; exists {
		t.Fatal("notification conversation should not be cached")
	}
	if len(store.conversations) != 2 || len(store.messages) != 3 || len(store.people) != 2 {
		t.Fatalf("stored conversation/message/people counts = %d/%d/%d", len(store.conversations), len(store.messages), len(store.people))
	}
	if store.people["8:orgid:a"].Name != "Ana" {
		t.Fatalf("people merge lost display name: %+v", store.people["8:orgid:a"])
	}
	if state := store.syncStates["19:chat@thread.v2"]; state.NewestMessageID != "m2" || state.LastSyncAt != "2026-01-02T03:04:05Z" || state.LastError != "" {
		t.Fatalf("chat state = %+v", state)
	}
	if state := store.syncStates["19:channel@thread.tacv2"]; state.NewestMessageID != "m3" {
		t.Fatalf("channel state = %+v", state)
	}
}

func TestSyncSingleConversationSkipsConversationListing(t *testing.T) {
	source := &fakeSource{
		messages: map[string]client.MessageResult{
			"19:chat@thread.v2": {Messages: []client.Message{{ID: "m1", Sender: "8:orgid:a", SenderName: "Ana"}}},
		},
	}
	store := newFakeStore()
	service := NewService(source, store)
	report, err := service.Sync(context.Background(), SyncOptions{ConversationID: "19:chat@thread.v2", MessagesPerConversation: 5})
	if err != nil {
		t.Fatal(err)
	}
	if source.conversationCalls != 0 || len(source.queryConversations) != 1 || source.queryConversations[0] != "19:chat@thread.v2" {
		t.Fatalf("unexpected source calls: list=%d queries=%+v", source.conversationCalls, source.queryConversations)
	}
	if source.queryCalls[0].Limit != 5 {
		t.Fatalf("message limit = %d", source.queryCalls[0].Limit)
	}
	if len(store.conversations) != 0 {
		t.Fatalf("single conversation sync should not synthesize conversation metadata: %+v", store.conversations)
	}
	if report.Conversations != 1 || report.Messages != 1 || report.People != 1 {
		t.Fatalf("report = %+v", report)
	}
	if state := store.syncStates["19:chat@thread.v2"]; state.NewestMessageID != "m1" || state.LastError != "" {
		t.Fatalf("state = %+v", state)
	}
}

func TestSyncPartialFailureAndEmptyResultPreserveState(t *testing.T) {
	now := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	source := &fakeSource{
		conversations: []client.Conversation{
			{ID: "conv1", Kind: client.ConversationKindChat},
			{ID: "conv2", Kind: client.ConversationKindChat},
			{ID: "conv3", Kind: client.ConversationKindChat},
		},
		messageErrors: map[string]error{"conv1": errors.New("boom")},
		messages: map[string]client.MessageResult{
			"conv2": {Messages: []client.Message{{ID: "m4", Sender: "8:orgid:b", SenderName: "Bo"}}},
			"conv3": {Messages: nil},
		},
	}
	store := newFakeStore()
	store.syncStates["conv1"] = SyncState{ConversationID: "conv1", NewestMessageID: "old1", LastSyncAt: "old", LastError: "previous"}
	store.syncStates["conv2"] = SyncState{ConversationID: "conv2", NewestMessageID: "old2", LastSyncAt: "old"}
	store.syncStates["conv3"] = SyncState{ConversationID: "conv3", NewestMessageID: "old3", LastSyncAt: "old"}
	service := NewService(source, store)
	service.now = func() time.Time { return now }

	report, err := service.Sync(context.Background(), SyncOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if report.Conversations != 3 || report.Messages != 1 || report.People != 1 || len(report.Errors) != 1 {
		t.Fatalf("report = %+v", report)
	}
	if report.Errors[0].ConversationID != "conv1" || report.Errors[0].Error != "boom" {
		t.Fatalf("sync error = %+v", report.Errors[0])
	}
	failed := store.syncStates["conv1"]
	if failed.NewestMessageID != "old1" || failed.LastError != "boom" || failed.LastSyncAt != "2026-02-03T04:05:06Z" {
		t.Fatalf("failed state = %+v", failed)
	}
	synced := store.syncStates["conv2"]
	if synced.NewestMessageID != "m4" || synced.LastError != "" || synced.LastSyncAt != "2026-02-03T04:05:06Z" {
		t.Fatalf("synced state = %+v", synced)
	}
	empty := store.syncStates["conv3"]
	if empty.NewestMessageID != "old3" || empty.LastError != "" || empty.LastSyncAt != "2026-02-03T04:05:06Z" {
		t.Fatalf("empty state = %+v", empty)
	}
}

func TestSyncErrorsAndCancellation(t *testing.T) {
	source := &fakeSource{conversationsErr: errors.New("list failed")}
	store := newFakeStore()
	service := NewService(source, store)
	report, err := service.Sync(context.Background(), SyncOptions{})
	if err == nil || err.Error() != "list failed" || report.Conversations != 0 {
		t.Fatalf("list error report=%+v err=%v", report, err)
	}
	if len(store.conversations) != 0 {
		t.Fatal("store should be untouched on list failure")
	}

	source = &fakeSource{
		conversations: []client.Conversation{{ID: "conv1", Kind: client.ConversationKindChat}},
		messages:      map[string]client.MessageResult{"conv1": {Messages: []client.Message{{ID: "m1"}}}},
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	service = NewService(source, newFakeStore())
	report, err = service.Sync(ctx, SyncOptions{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context cancellation, got %v report=%+v", err, report)
	}
	if len(source.queryCalls) != 0 {
		t.Fatalf("expected no message fetch after cancellation: %+v", source.queryCalls)
	}
}
