package sqlite

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
)

func TestStatusAndClear(t *testing.T) {
	store, _ := openTestStore(t)
	ctx := context.Background()
	if err := store.UpsertConversations(ctx, []client.Conversation{
		{ID: "conv1", Kind: client.ConversationKindChat, Topic: "One"},
		{ID: "conv2", Kind: client.ConversationKindChat, Topic: "Two"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.UpsertMessages(ctx, "conv1", []client.Message{{ID: "m1", Sender: "8:orgid:a", Text: "one", Time: "2026-01-01T10:00:00Z"}}); err != nil {
		t.Fatal(err)
	}
	if err := store.UpsertMessages(ctx, "conv2", []client.Message{{ID: "m2", Sender: "8:orgid:b", Text: "two", Time: "2026-01-01T11:00:00Z"}}); err != nil {
		t.Fatal(err)
	}
	if err := store.UpsertPeople(ctx, []client.Person{{MRI: "8:orgid:a", Name: "Ana"}, {MRI: "8:orgid:b", Name: "Bo"}}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveSyncState(ctx, app.SyncState{ConversationID: "conv1", NewestMessageID: "m1"}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveSyncState(ctx, app.SyncState{ConversationID: "conv2", NewestMessageID: "m2"}); err != nil {
		t.Fatal(err)
	}
	status, err := store.Status(ctx)
	if err != nil || status.Conversations != 2 || status.Messages != 2 || status.People != 2 {
		t.Fatalf("status before clear = %+v err = %v", status, err)
	}
	if err := store.Clear(ctx, "conv1"); err != nil {
		t.Fatal(err)
	}
	status, err = store.Status(ctx)
	if err != nil || status.Conversations != 1 || status.Messages != 1 || status.People != 2 {
		t.Fatalf("status after conversation clear = %+v err = %v", status, err)
	}
	if state, err := store.SyncState(ctx, "conv1"); err != nil || state.NewestMessageID != "" {
		t.Fatalf("cleared state = %+v err = %v", state, err)
	}
	if state, err := store.SyncState(ctx, "conv2"); err != nil || state.NewestMessageID != "m2" {
		t.Fatalf("kept state = %+v err = %v", state, err)
	}
	remaining, err := store.Messages(ctx, app.MessageQuery{ConversationID: "conv2"})
	if err != nil || len(remaining) != 1 || remaining[0].ID != "m2" {
		t.Fatalf("remaining messages = %+v err = %v", remaining, err)
	}
	if err := store.Clear(ctx, "conv1"); err != nil {
		t.Fatalf("clearing missing conversation: %v", err)
	}
	if err := store.Clear(ctx, ""); err != nil {
		t.Fatal(err)
	}
	status, err = store.Status(ctx)
	if err != nil || status.Conversations != 0 || status.Messages != 0 || status.People != 0 {
		t.Fatalf("status after full clear = %+v err = %v", status, err)
	}
	if people, err := store.People(ctx, "8:orgid:a"); err != nil || len(people) != 0 {
		t.Fatalf("people after clear = %+v err = %v", people, err)
	}
	if err := store.UpsertMessages(ctx, "conv3", []client.Message{{ID: "m3", Text: "after clear", Time: "2026-01-03T10:00:00Z"}}); err != nil {
		t.Fatalf("store should remain usable: %v", err)
	}
	if _, err := os.Stat(store.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stat cache: %v", err)
	}
}
