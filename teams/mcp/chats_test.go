package mcp_test

import (
	"strings"
	"testing"

	"github.com/eduvhc/connectors/teams/client"
)

func TestChatsChannelsAndPeople(t *testing.T) {
	longPreview := strings.Repeat("x", 200)
	fake := &fakeBackend{
		chats: []client.Conversation{
			{ID: "chat1", Kind: "chat", Topic: "Alpha", LastMessage: &client.MessagePreview{Time: "2026-01-01T10:00:00Z", Text: longPreview}},
			{ID: "chat2", Kind: "chat", Members: []string{"Bob", "Ana"}},
		},
		channels: []client.Channel{
			{ID: "c1", TeamName: "Alpha", DisplayName: "General", MembershipType: "standard"},
			{ID: "c2", TeamName: "Beta", DisplayName: "Projects", MembershipType: "private"},
		},
		people: func() []client.Person {
			people := make([]client.Person, 15)
			for index := range people {
				people[index] = client.Person{MRI: "8:orgid:" + string(rune('a'+index)), Name: "Rui Person"}
			}
			return people
		}(),
	}
	harness := newTestServer(t, fake)
	text, isError := harness.call(t, "chats", map[string]any{})
	if isError {
		t.Fatalf("chats error: %s", text)
	}
	chats := decode[map[string]any](t, text)
	items, _ := chats["chats"].([]any)
	if len(items) != 2 || fake.chatLimits[len(fake.chatLimits)-1] != 10 {
		t.Fatalf("chats = %s limits=%v", text, fake.chatLimits)
	}
	first := items[0].(map[string]any)
	if first["name"] != "Alpha" || len([]rune(first["lastMessagePreview"].(string))) > 120 {
		t.Fatalf("first chat = %+v", first)
	}
	second := items[1].(map[string]any)
	if second["name"] != "Bob, Ana" {
		t.Fatalf("second chat = %+v", second)
	}
	_, _ = harness.call(t, "chats", map[string]any{"limit": "99"})
	if fake.chatLimits[len(fake.chatLimits)-1] != 50 {
		t.Fatalf("chat cap = %v", fake.chatLimits)
	}

	text, isError = harness.call(t, "channels", map[string]any{"filter": "proj"})
	if isError {
		t.Fatalf("channels error: %s", text)
	}
	channels := decode[map[string]any](t, text)
	channelItems, _ := channels["channels"].([]any)
	if len(channelItems) != 1 || channelItems[0].(map[string]any)["id"] != "c2" {
		t.Fatalf("channels = %s", text)
	}

	text, isError = harness.call(t, "people", map[string]any{"query": "Rui"})
	if isError {
		t.Fatalf("people error: %s", text)
	}
	people := decode[map[string]any](t, text)
	peopleItems, _ := people["people"].([]any)
	if len(peopleItems) != 10 || people["truncated"] != true || fake.peopleCalls != 1 {
		t.Fatalf("people = %s calls=%d", text, fake.peopleCalls)
	}
	text, isError = harness.call(t, "people", map[string]any{})
	if !isError || !strings.Contains(text, "query") {
		t.Fatalf("missing query = %v %s", isError, text)
	}
}
