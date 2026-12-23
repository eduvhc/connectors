package mcp_test

import (
	"strings"
	"testing"
	"time"

	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
)

func TestSyncCachedReadsAndCacheStatus(t *testing.T) {
	fake := &fakeBackend{
		conversations: []client.Conversation{{ID: "conv1", Kind: client.ConversationKindChat, Topic: "Team chat"}},
		messageResult: client.MessageResult{Messages: []client.Message{
			{ID: "m1", Sender: "8:orgid:a", SenderName: "Ana", Text: "cached hello", Time: "2026-01-01T10:00:00Z"},
		}},
	}
	harness := newTestServer(t, fake)
	text, isError := harness.call(t, "chats", map[string]any{"cached": true})
	if !isError || !strings.Contains(text, "run tms sync") {
		t.Fatalf("missing cache = %v %s", isError, text)
	}
	text, isError = harness.call(t, "cache_status", nil)
	if !isError || !strings.Contains(text, "run tms sync") {
		t.Fatalf("missing cache status = %v %s", isError, text)
	}

	text, isError = harness.call(t, "sync", map[string]any{})
	if isError {
		t.Fatalf("sync error: %s", text)
	}
	report := decode[map[string]any](t, text)
	if report["conversations"] != float64(1) || report["messages"] != float64(1) || report["people"] != float64(1) {
		t.Fatalf("sync report = %s", text)
	}
	if fake.conversationLimit != 25 || fake.messageQueries[0].Limit != 50 {
		t.Fatalf("sync defaults conversation=%d query=%+v", fake.conversationLimit, fake.messageQueries)
	}
	queryCalls := len(fake.messageQueries)
	text, isError = harness.call(t, "chats", map[string]any{"cached": true})
	if isError || !strings.Contains(text, "Team chat") {
		t.Fatalf("cached chats = %v %s", isError, text)
	}
	text, isError = harness.call(t, "messages", map[string]any{"conversation": "conv1", "cached": true})
	if isError || !strings.Contains(text, "cached hello") || len(fake.messageQueries) != queryCalls {
		t.Fatalf("cached messages = %v %s calls=%d", isError, text, len(fake.messageQueries))
	}
	text, isError = harness.call(t, "cache_status", nil)
	if isError {
		t.Fatalf("cache status error: %s", text)
	}
	status := decode[app.CacheStatus](t, text)
	if status.Path != harness.path || status.Conversations != 1 || status.Messages != 1 || status.People != 1 {
		t.Fatalf("cache status = %+v path=%s", status, harness.path)
	}

	fake.messageQueries = nil
	text, isError = harness.call(t, "sync", map[string]any{"limit": "2", "messages": "3"})
	if isError {
		t.Fatalf("sync numeric error: %s", text)
	}
	if fake.conversationLimit != 2 || fake.messageQueries[0].Limit != 3 {
		t.Fatalf("sync numeric conversation=%d query=%+v", fake.conversationLimit, fake.messageQueries)
	}
	link := "https://teams.microsoft.com/l/message/19%3Aabc%40thread.tacv2/123"
	_, isError = harness.call(t, "sync", map[string]any{"conversation": link})
	if isError || fake.queryConversations[len(fake.queryConversations)-1] != "19:abc@thread.tacv2" {
		t.Fatalf("sync link conversation=%s isError=%v", fake.queryConversations[len(fake.queryConversations)-1], isError)
	}
	fake.messageErrors = map[string]error{"conv1": &client.APIError{Status: 500}}
	text, isError = harness.call(t, "sync", map[string]any{})
	if isError {
		t.Fatalf("partial sync should return report: %s", text)
	}
	partial := decode[map[string]any](t, text)
	partialErrors, _ := partial["errors"].([]any)
	if len(partialErrors) != 1 || partialErrors[0].(map[string]any)["conversationId"] != "conv1" {
		t.Fatalf("partial sync = %s", text)
	}
}

func TestSyncLimitsAreClamped(t *testing.T) {
	fake := &fakeBackend{conversations: []client.Conversation{{ID: "conv1", Kind: client.ConversationKindChat}}}
	harness := newTestServer(t, fake)
	if text, isError := harness.call(t, "sync", map[string]any{"limit": 100000, "messages": 100000}); isError {
		t.Fatalf("sync error: %s", text)
	}
	if fake.conversationLimit != 50 || fake.messageQueries[0].Limit != 100 {
		t.Fatalf("limits = %d / %d, want 50 / 100", fake.conversationLimit, fake.messageQueries[0].Limit)
	}
}

func TestSyncStopsAtItsTimeBudget(t *testing.T) {
	fake := &fakeBackend{
		conversations: []client.Conversation{{ID: "conv1", Kind: client.ConversationKindChat}},
		blockMessages: true,
		syncBudget:    100 * time.Millisecond,
	}
	harness := newTestServer(t, fake)
	started := time.Now()
	text, isError := harness.call(t, "sync", map[string]any{})
	if isError {
		t.Fatalf("a spent budget should return the partial report: %s", text)
	}
	if time.Since(started) > 5*time.Second || !strings.Contains(text, "time budget") {
		t.Fatalf("sync = %s after %v", text, time.Since(started))
	}
}

func TestSyncReportsABadRetentionSetting(t *testing.T) {
	harness := newTestServer(t, &fakeBackend{})
	t.Setenv(app.RetentionEnv, "soon")
	text, isError := harness.call(t, "sync", map[string]any{})
	if !isError || !strings.Contains(text, app.RetentionEnv) {
		t.Fatalf("sync = %v %s", isError, text)
	}
}
