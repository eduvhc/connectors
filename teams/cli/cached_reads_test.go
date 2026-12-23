package cli

import (
	"strings"
	"testing"

	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
)

func TestChatsCachedFlagAndRemoteDefault(t *testing.T) {
	backend := &fakeBackend{
		chats: []client.Conversation{{ID: "chat-remote", Kind: client.ConversationKindChat, Topic: "Remote"}},
	}
	store := &cliStore{
		conversations: []client.Conversation{
			{ID: "chat-cached", Kind: client.ConversationKindChat, Topic: "Cached"},
			{ID: "channel-cached", Kind: client.ConversationKindChannel, Topic: "Channel"},
		},
	}

	remote := newHarness(backend, nil)
	if code := remote.run("chats", "--json", "-n", "3"); code != 0 {
		t.Fatalf("remote chats failed: %d %s", code, remote.err.String())
	}
	if !strings.Contains(remote.out.String(), "chat-remote") || remote.storeCalls != 0 || backend.chatCalls != 1 {
		t.Fatalf("remote chats output=%s storeCalls=%d chatCalls=%d", remote.out.String(), remote.storeCalls, backend.chatCalls)
	}

	cached := newHarness(backend, store)
	if code := cached.run("chats", "--cached", "--json", "-n", "2"); code != 0 {
		t.Fatalf("cached chats failed: %d %s", code, cached.err.String())
	}
	if !strings.Contains(cached.out.String(), "chat-cached") || strings.Contains(cached.out.String(), "channel-cached") {
		t.Fatalf("cached chats output = %s", cached.out.String())
	}
	if cached.clientCalls != 0 || cached.storeCalls != 1 || store.closeCalls != 1 {
		t.Fatalf("cached calls client=%d store=%d close=%d", cached.clientCalls, cached.storeCalls, store.closeCalls)
	}
	if store.conversationQuery != (app.ConversationQuery{Kind: client.ConversationKindChat, Limit: 2}) {
		t.Fatalf("stored conversation query = %+v", store.conversationQuery)
	}
	if code := cached.run("chats", "--cached", "extra"); code != 2 {
		t.Fatalf("chats with positional args = %d", code)
	}
}

func TestCachedMessagesFilterAndPersonResolution(t *testing.T) {
	backend := &fakeBackend{}
	store := &cliStore{
		messages: []client.Message{
			{ID: "m1", ConversationID: "conv1", Sender: "8:orgid:1", SenderName: "Rui Gaspar", Text: "hello", Time: "2026-01-01T10:00:00Z"},
			{ID: "m2", ConversationID: "conv1", Sender: "8:orgid:2", SenderName: "Rui Silva", Text: "other", Time: "2026-01-01T11:00:00Z"},
		},
		people: []client.Person{
			{MRI: "8:orgid:1", Name: "Rui Gaspar", Email: "rui.gaspar@example.com"},
			{MRI: "8:orgid:2", Name: "Rui Silva", Email: "rui.silva@example.com"},
		},
	}
	harness := newHarness(backend, store)
	if code := harness.run("messages", "conv1", "--cached", "--from", "Rui Gaspar", "-n", "5", "--json"); code != 0 {
		t.Fatalf("cached filtered messages failed: %d %s", code, harness.err.String())
	}
	if !strings.Contains(harness.out.String(), "hello") || strings.Contains(harness.out.String(), "other") {
		t.Fatalf("filtered output = %s", harness.out.String())
	}
	if store.messageQuery != (app.MessageQuery{ConversationID: "conv1", FromMRI: "8:orgid:1", Limit: 5}) {
		t.Fatalf("message query = %+v", store.messageQuery)
	}
	if harness.clientCalls != 0 || harness.storeCalls != 1 || store.closeCalls != 1 {
		t.Fatalf("cached message calls client=%d store=%d close=%d", harness.clientCalls, harness.storeCalls, store.closeCalls)
	}

	if code := harness.run("messages", "conv1", "--cached", "--from", "Rui", "-n", "5"); code != 1 {
		t.Fatalf("ambiguous cached filter = %d", code)
	}
	if !strings.Contains(harness.err.String(), "More than one person matches") || !strings.Contains(harness.err.String(), "Rui Gaspar") || !strings.Contains(harness.err.String(), "Rui Silva") {
		t.Fatalf("ambiguous output = %s", harness.err.String())
	}
	messageCalls := store.messageCalls
	peopleCalls := store.peopleCalls
	if code := harness.run("messages", "conv1", "--cached", "--from", "8:orgid:1", "--thread", "root1", "--json"); code != 0 {
		t.Fatalf("cached direct MRI failed: %d %s", code, harness.err.String())
	}
	if store.peopleCalls != peopleCalls {
		t.Fatal("direct MRI should not query cached people")
	}
	if store.messageCalls != messageCalls+1 || store.messageQuery.FromMRI != "8:orgid:1" || store.messageQuery.ThreadRoot != "root1" {
		t.Fatalf("updated message query = %+v calls %d", store.messageQuery, store.messageCalls)
	}
}

func TestPeopleFindRemoteAndCached(t *testing.T) {
	backend := &fakeBackend{people: []client.Person{{MRI: "8:orgid:remote", Name: "Remote Person"}}}
	store := &cliStore{people: []client.Person{
		{MRI: "8:orgid:1", Name: "Rui Gaspar", Email: "rui.gaspar@example.com"},
		{MRI: "8:orgid:2", Name: "Rui Silva", Email: "rui.silva@example.com"},
	}}

	remote := newHarness(backend, nil)
	if code := remote.run("people", "find", "Rui", "--json"); code != 0 {
		t.Fatalf("remote people find failed: %d %s", code, remote.err.String())
	}
	if !strings.Contains(remote.out.String(), "8:orgid:remote") || backend.peopleCalls != 1 || remote.storeCalls != 0 {
		t.Fatalf("remote people output=%s calls=%d store=%d", remote.out.String(), backend.peopleCalls, remote.storeCalls)
	}

	cached := newHarness(backend, store)
	if code := cached.run("people", "find", "Rui", "--cached", "--json"); code != 0 {
		t.Fatalf("cached people find failed: %d %s", code, cached.err.String())
	}
	if !strings.Contains(cached.out.String(), "8:orgid:1") || !strings.Contains(cached.out.String(), "8:orgid:2") {
		t.Fatalf("cached people output = %s", cached.out.String())
	}
	if cached.clientCalls != 0 || backend.peopleCalls != 1 || store.peopleQuery != "Rui" {
		t.Fatalf("cached people calls client=%d sourceCalls=%d query=%q", cached.clientCalls, backend.peopleCalls, store.peopleQuery)
	}
}
