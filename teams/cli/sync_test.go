package cli

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
)

func TestSyncCommandAndPartialFailure(t *testing.T) {
	backend := &fakeBackend{
		conversations: []client.Conversation{
			{ID: "conv1", Kind: client.ConversationKindChat, Topic: "Chat"},
			{ID: "conv2", Kind: client.ConversationKindChannel, Topic: "Channel"},
		},
		results: map[string]client.MessageResult{
			"conv1": {Messages: []client.Message{{ID: "m1", Sender: "8:orgid:a", SenderName: "Ana"}}},
			"conv2": {Messages: []client.Message{{ID: "m2", Sender: "8:orgid:b", SenderName: "Bo"}}},
		},
	}
	store := &cliStore{}
	harness := newHarness(backend, store)
	if code := harness.run("sync", "--json", "--limit", "4", "--messages", "7"); code != 0 {
		t.Fatalf("sync failed: %d %s", code, harness.err.String())
	}
	var report app.SyncReport
	if err := json.Unmarshal(harness.out.Bytes(), &report); err != nil {
		t.Fatalf("sync output not json: %v %s", err, harness.out.String())
	}
	if report.Conversations != 2 || report.Messages != 2 || report.People != 2 || len(report.Errors) != 0 {
		t.Fatalf("sync report = %+v", report)
	}
	if backend.conversationCalls != 1 || backend.queryCalls != 2 || backend.lastQuery.Limit != 7 {
		t.Fatalf("sync calls conversations=%d queries=%d lastQuery=%+v", backend.conversationCalls, backend.queryCalls, backend.lastQuery)
	}
	if len(store.upsertedConversations) != 2 || len(store.upsertedMessages) != 2 || len(store.upsertedPeople) != 2 {
		t.Fatalf("stored upserts conversations=%d messages=%d people=%d", len(store.upsertedConversations), len(store.upsertedMessages), len(store.upsertedPeople))
	}
	if state := store.syncStates["conv1"]; state.NewestMessageID != "m1" || state.LastSyncAt == "" {
		t.Fatalf("sync state = %+v", state)
	}
	if store.closeCalls != 1 {
		t.Fatalf("store not closed: %d", store.closeCalls)
	}

	backend.conversations = []client.Conversation{
		{ID: "conv1", Kind: client.ConversationKindChat},
		{ID: "conv2", Kind: client.ConversationKindChannel},
	}
	backend.results = map[string]client.MessageResult{
		"conv2": {Messages: []client.Message{{ID: "m2", Sender: "8:orgid:b", SenderName: "Bo"}}},
	}
	backend.messageErrors = map[string]error{"conv1": errors.New("boom")}
	failureStore := &cliStore{}
	failure := newHarness(backend, failureStore)
	if code := failure.run("sync", "--json"); code != 1 {
		t.Fatalf("partial sync code = %d out=%s err=%s", code, failure.out.String(), failure.err.String())
	}
	if !strings.Contains(failure.err.String(), "conv1") || !strings.Contains(failure.err.String(), "boom") {
		t.Fatalf("partial sync stderr = %s", failure.err.String())
	}
	var failedReport app.SyncReport
	if err := json.Unmarshal(failure.out.Bytes(), &failedReport); err != nil {
		t.Fatalf("partial sync json: %v %s", err, failure.out.String())
	}
	if len(failedReport.Errors) != 1 || failedReport.Errors[0].ConversationID != "conv1" {
		t.Fatalf("partial report = %+v", failedReport)
	}

	backend.messageErrors = nil
	backend.results = map[string]client.MessageResult{"19:abc@thread.tacv2": {Messages: []client.Message{{ID: "m3"}}}}
	singleStore := &cliStore{}
	single := newHarness(backend, singleStore)
	link := "https://teams.microsoft.com/l/message/19%3Aabc%40thread.tacv2/123"
	if code := single.run("sync", "--conversation", link, "--json"); code != 0 {
		t.Fatalf("single sync failed: %d %s", code, single.err.String())
	}
	if backend.lastConversationID != "19:abc@thread.tacv2" || singleStore.syncStates["19:abc@thread.tacv2"].NewestMessageID != "m3" {
		t.Fatalf("single sync conversation=%q state=%+v", backend.lastConversationID, singleStore.syncStates["19:abc@thread.tacv2"])
	}

	humanStore := &cliStore{}
	humanBackend := &fakeBackend{
		conversations: []client.Conversation{{ID: "conv1", Kind: client.ConversationKindChat}},
		results:       map[string]client.MessageResult{"conv1": {Messages: []client.Message{{ID: "m1", Sender: "8:orgid:a", SenderName: "Ana"}}}},
	}
	human := newHarness(humanBackend, humanStore)
	if code := human.run("sync"); code != 0 || !strings.Contains(human.out.String(), "Synced 1 conversations, 1 messages, 1 people.") {
		t.Fatalf("human sync = %d out=%s err=%s", code, human.out.String(), human.err.String())
	}
	if code := human.run("sync", "extra"); code != 2 {
		t.Fatalf("sync positional args = %d", code)
	}
	if code := human.run("sync", "--limit", "0"); code != 2 {
		t.Fatalf("sync invalid limit = %d", code)
	}
}
