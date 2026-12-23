package mcp_test

import (
	"strings"
	"testing"

	"github.com/eduvhc/connectors/teams/client"
)

func TestMessagesTrimsDefaultsAndErrors(t *testing.T) {
	fake := &fakeBackend{
		person: client.Person{MRI: "8:orgid:1", Name: "Rui"},
		messageResult: client.MessageResult{Messages: []client.Message{
			{ID: "m1", SenderName: "Ana", Text: "hello\n> quoted\n--\nsignature", Time: "2026-07-01T10:00:00Z", ReplyCount: 2},
			{ID: "m2", SenderName: "Bo", Text: "plain", Time: "2026-07-01T11:00:00Z"},
		}},
	}
	harness := newTestServer(t, fake)
	text, isError := harness.call(t, "messages", map[string]any{})
	if !isError || !strings.Contains(text, "conversation") {
		t.Fatalf("missing conversation = %v %s", isError, text)
	}
	link := "https://teams.microsoft.com/l/message/19%3Aabc%40thread.tacv2/123"
	text, isError = harness.call(t, "messages", map[string]any{
		"conversation": link,
		"limit":        "5",
		"from":         "Rui",
		"thread":       "root",
	})
	if isError {
		t.Fatalf("messages error: %s", text)
	}
	output := decode[map[string]any](t, text)
	items, _ := output["messages"].([]any)
	if len(items) != 2 {
		t.Fatalf("messages = %s", text)
	}
	first := items[0].(map[string]any)
	if first["text"] != "hello" || first["time"] != "2026-07-01T11:00:00+01:00" || first["replyCount"] != float64(2) {
		t.Fatalf("first message = %+v", first)
	}
	query := fake.messageQueries[len(fake.messageQueries)-1]
	if fake.queryConversations[len(fake.queryConversations)-1] != "19:abc@thread.tacv2" || query.Limit != 5 || query.FromMRI != "8:orgid:1" || query.ThreadRoot != "root" {
		t.Fatalf("message query = %+v conversation=%s", query, fake.queryConversations[len(fake.queryConversations)-1])
	}
	if len(fake.resolveQueries) != 1 || fake.resolveQueries[0] != "Rui" {
		t.Fatalf("resolve queries = %v", fake.resolveQueries)
	}

	fake.messageQueries = nil
	_, isError = harness.call(t, "messages", map[string]any{"conversation": "conv1"})
	if isError || fake.messageQueries[len(fake.messageQueries)-1].Limit != 20 {
		t.Fatalf("default message limit query=%+v isError=%v", fake.messageQueries, isError)
	}
	_, isError = harness.call(t, "messages", map[string]any{"conversation": "conv1", "limit": 99})
	if isError || fake.messageQueries[len(fake.messageQueries)-1].Limit != 50 {
		t.Fatalf("message cap query=%+v isError=%v", fake.messageQueries, isError)
	}

	fake.messageResult = client.MessageResult{Messages: []client.Message{{ID: "m1", Text: "x"}}, Scanned: 7, Truncated: true}
	text, isError = harness.call(t, "messages", map[string]any{"conversation": "conv1"})
	if isError {
		t.Fatalf("truncated messages error: %s", text)
	}
	truncated := decode[map[string]any](t, text)
	if truncated["truncated"] != true || !strings.Contains(truncated["hint"].(string), "7") {
		t.Fatalf("truncated messages = %s", text)
	}

	bigMessages := make([]client.Message, 6)
	for index := range bigMessages {
		bigMessages[index] = client.Message{ID: "big", Text: strings.Repeat("z", 5000), Time: "2026-07-01T10:00:00Z"}
	}
	fake.messageResult = client.MessageResult{Messages: bigMessages}
	text, isError = harness.call(t, "messages", map[string]any{"conversation": "conv1"})
	if isError {
		t.Fatalf("large messages error: %s", text)
	}
	large := decode[map[string]any](t, text)
	largeItems, _ := large["messages"].([]any)
	if large["truncated"] != true || len(largeItems) >= len(bigMessages) || len(text) > 16*1024+600 {
		t.Fatalf("large messages len=%d truncated=%v bytes=%d", len(largeItems), large["truncated"], len(text))
	}

	fake.resolveErr = &client.AmbiguousPersonError{Query: "Rui", Candidates: []client.Person{{Name: "Rui One", Email: "one@example.com", MRI: "8:orgid:1"}, {Name: "Rui Two", Email: "two@example.com", MRI: "8:orgid:2"}}}
	text, isError = harness.call(t, "messages", map[string]any{"conversation": "conv1", "from": "Rui"})
	if !isError || !strings.Contains(text, "more than one person") || !strings.Contains(text, "one@example.com") {
		t.Fatalf("ambiguous from = %v %s", isError, text)
	}
	fake.resolveErr = nil
	fake.messageErr = &client.AuthError{Reason: "expired"}
	text, isError = harness.call(t, "messages", map[string]any{"conversation": "conv1"})
	if !isError || !strings.Contains(text, "run tms login on the machine that holds the sign-in") {
		t.Fatalf("auth error = %v %s", isError, text)
	}
}
