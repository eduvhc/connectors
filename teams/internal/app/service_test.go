package app

import (
	"context"
	"errors"
	"testing"

	"github.com/eduvhc/connectors/teams/client"
)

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
