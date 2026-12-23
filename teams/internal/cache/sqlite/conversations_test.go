package sqlite

import (
	"context"
	"testing"

	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
)

func TestConversationsUpsertQueryAndUpdate(t *testing.T) {
	store, path := openTestStore(t)
	ctx := context.Background()
	first := client.Conversation{
		ID:         "19:chat@thread.v2",
		Kind:       client.ConversationKindChat,
		Topic:      "Alpha",
		ThreadType: "chat",
		Members:    []string{"Ana", "Bo"},
		LastMessage: &client.MessagePreview{
			ID: "m2", Sender: "8:orgid:a", SenderName: "Ana", Text: "hello", Content: "<p>hello</p>",
			MessageType: "Text", Time: "2026-01-02T10:00:00Z",
		},
	}
	second := client.Conversation{ID: "19:channel@thread.tacv2", Kind: client.ConversationKindChannel, Topic: "General"}
	if err := store.UpsertConversations(ctx, []client.Conversation{first, second}); err != nil {
		t.Fatal(err)
	}
	all, err := store.Conversations(ctx, app.ConversationQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || all[0].ID != first.ID || all[1].ID != second.ID {
		t.Fatalf("conversations order = %+v", all)
	}
	if all[0].LastMessage == nil || all[0].LastMessage.Text != "hello" || all[0].LastMessage.Content != "<p>hello</p>" {
		t.Fatalf("last message = %+v", all[0].LastMessage)
	}
	if len(all[0].Members) != 2 || all[0].Members[0] != "Ana" {
		t.Fatalf("members = %+v", all[0].Members)
	}
	if all[1].LastMessage != nil {
		t.Fatalf("expected nil last message, got %+v", all[1].LastMessage)
	}
	chats, err := store.Conversations(ctx, app.ConversationQuery{Kind: client.ConversationKindChat})
	if err != nil || len(chats) != 1 || chats[0].ID != first.ID {
		t.Fatalf("filtered chats = %+v err = %v", chats, err)
	}
	channels, err := store.Conversations(ctx, app.ConversationQuery{Kind: client.ConversationKindChannel})
	if err != nil || len(channels) != 1 || channels[0].ID != second.ID {
		t.Fatalf("filtered channels = %+v err = %v", channels, err)
	}
	limited, err := store.Conversations(ctx, app.ConversationQuery{Limit: 1})
	if err != nil || len(limited) != 1 || limited[0].ID != first.ID {
		t.Fatalf("limited conversations = %+v err = %v", limited, err)
	}
	updated := second
	updated.Topic = "General renamed"
	updated.LastMessage = &client.MessagePreview{ID: "m3", Text: "newer", Time: "2026-01-03T10:00:00Z"}
	if err := store.UpsertConversations(ctx, []client.Conversation{updated}); err != nil {
		t.Fatal(err)
	}
	all, err = store.Conversations(ctx, app.ConversationQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || all[0].ID != second.ID || all[0].Topic != "General renamed" || all[0].LastMessage.Text != "newer" {
		t.Fatalf("updated conversations = %+v", all)
	}
	status, err := store.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if status.Path != path || status.Conversations != 2 {
		t.Fatalf("status = %+v path = %s", status, path)
	}
}
