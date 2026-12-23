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

func TestServiceReadModes(t *testing.T) {
	source := &fakeSource{
		chats:  []client.Conversation{{ID: "chat1", Kind: client.ConversationKindChat}},
		person: client.Person{MRI: "8:orgid:source", Name: "Remote Person"},
		people: []client.Person{{MRI: "8:orgid:search", Name: "Search Person"}},
		messages: map[string]client.MessageResult{
			"conv1": {Messages: []client.Message{{ID: "remote-m1"}}},
		},
	}
	store := newFakeStore()
	store.conversations["chat1"] = client.Conversation{ID: "chat1", Kind: client.ConversationKindChat}
	store.conversations["channel1"] = client.Conversation{ID: "channel1", Kind: client.ConversationKindChannel}
	store.messages["cached-m1"] = client.Message{
		ID: "cached-m1", ConversationID: "conv1", Sender: "8:orgid:a", SenderName: "Ana",
		Text: "cached", Time: "2026-01-01T10:00:00Z", RootMessageID: "root1",
	}
	store.people["8:orgid:1"] = client.Person{MRI: "8:orgid:1", Name: "Rui Gaspar", Email: "rui.gaspar@example.com"}
	store.people["8:orgid:2"] = client.Person{MRI: "8:orgid:2", Name: "Rui Silva", Email: "rui.silva@example.com"}
	service := NewService(source, store)
	ctx := context.Background()

	chats, err := service.Chats(ctx, 3, ReadOptions{})
	if err != nil || len(chats) != 1 || chats[0].ID != "chat1" || source.chatLimit != 3 || store.conversationCalls != 0 {
		t.Fatalf("remote chats = %+v err=%v sourceCalls=%d storeCalls=%d", chats, err, source.chatCalls, store.conversationCalls)
	}
	chats, err = service.Chats(ctx, 2, ReadOptions{Cached: true})
	if err != nil || len(chats) != 1 || chats[0].ID != "chat1" {
		t.Fatalf("cached chats = %+v err=%v", chats, err)
	}
	if store.conversationQuery.Kind != client.ConversationKindChat || store.conversationQuery.Limit != 2 || source.chatCalls != 1 {
		t.Fatalf("cached chat query = %+v sourceCalls=%d", store.conversationQuery, source.chatCalls)
	}

	query := client.MessageQuery{Limit: 2, ThreadRoot: "root1", FromMRI: "8:orgid:a", ScanLimit: 100}
	result, err := service.Messages(ctx, "conv1", query, ReadOptions{})
	if err != nil || len(result.Messages) != 1 || result.Messages[0].ID != "remote-m1" {
		t.Fatalf("remote messages = %+v err=%v", result, err)
	}
	if len(source.queryCalls) != 1 || source.queryCalls[0] != query || store.messageCalls != 0 {
		t.Fatalf("remote message query = %+v storeCalls=%d", source.queryCalls, store.messageCalls)
	}
	result, err = service.Messages(ctx, "conv1", query, ReadOptions{Cached: true})
	if err != nil || len(result.Messages) != 1 || result.Messages[0].ID != "cached-m1" {
		t.Fatalf("cached messages = %+v err=%v", result, err)
	}
	if store.messageQuery != (MessageQuery{ConversationID: "conv1", ThreadRoot: "root1", FromMRI: "8:orgid:a", Limit: 2}) {
		t.Fatalf("cached message query = %+v", store.messageQuery)
	}
	if len(source.queryCalls) != 1 {
		t.Fatalf("cached messages called source: %+v", source.queryCalls)
	}

	people, err := service.People(ctx, " Rui ", ReadOptions{})
	if err != nil || len(people) != 1 || people[0].MRI != "8:orgid:search" || source.lastPeopleQuery != "Rui" {
		t.Fatalf("remote people = %+v err=%v query=%q", people, err, source.lastPeopleQuery)
	}
	people, err = service.People(ctx, "Rui", ReadOptions{Cached: true})
	if err != nil || len(people) != 2 || store.lastPeopleQuery != "Rui" {
		t.Fatalf("cached people = %+v err=%v query=%q", people, err, store.lastPeopleQuery)
	}
	if source.peopleCalls != 1 {
		t.Fatalf("cached people called source: %d", source.peopleCalls)
	}
	if _, err := service.People(ctx, " ", ReadOptions{}); err == nil {
		t.Fatal("expected empty people query error")
	}

	person, err := service.ResolvePerson(ctx, "Rui", ReadOptions{})
	if err != nil || person.MRI != "8:orgid:source" || source.lastResolveQuery != "Rui" {
		t.Fatalf("remote resolve = %+v err=%v", person, err)
	}
	person, err = service.ResolvePerson(ctx, "8:raw:mri", ReadOptions{Cached: true})
	if err != nil || person.MRI != "8:raw:mri" || source.resolveCalls != 1 || store.peopleCalls != 1 {
		t.Fatalf("cached direct mri = %+v err=%v source=%d store=%d", person, err, source.resolveCalls, store.peopleCalls)
	}
	_, err = service.ResolvePerson(ctx, "Rui", ReadOptions{Cached: true})
	var ambiguous *client.AmbiguousPersonError
	if !errors.As(err, &ambiguous) || len(ambiguous.Candidates) != 2 {
		t.Fatalf("cached ambiguity = %v", err)
	}
	person, err = service.ResolvePerson(ctx, "Rui Gaspar", ReadOptions{Cached: true})
	if err != nil || person.MRI != "8:orgid:1" {
		t.Fatalf("cached exact resolve = %+v err=%v", person, err)
	}
	_, err = service.ResolvePerson(ctx, "Nobody", ReadOptions{Cached: true})
	if !errors.Is(err, client.ErrPersonNotFound) {
		t.Fatalf("cached not found = %v", err)
	}
	if _, err := service.ResolvePerson(ctx, "", ReadOptions{}); err == nil {
		t.Fatal("expected empty resolve query error")
	}
	if source.resolveCalls != 1 {
		t.Fatalf("cached resolve called source: %d", source.resolveCalls)
	}
}

func TestServiceStatusAndClearDelegate(t *testing.T) {
	store := newFakeStore()
	store.status = CacheStatus{Path: "/tmp/cache.db", Conversations: 2, Messages: 5, People: 1}
	service := NewService(nil, store)
	status, err := service.Status(context.Background())
	if err != nil || status != store.status || store.statusCalls != 1 {
		t.Fatalf("status = %+v err=%v calls=%d", status, err, store.statusCalls)
	}
	if err := service.Clear(context.Background(), "conv1"); err != nil || store.clearConversation != "conv1" || store.clearCalls != 1 {
		t.Fatalf("clear err=%v conversation=%q calls=%d", err, store.clearConversation, store.clearCalls)
	}
}
