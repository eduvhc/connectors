package sqlite

import (
	"context"
	"testing"

	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
)

func TestMessagesUpsertFilterAndOrder(t *testing.T) {
	store, _ := openTestStore(t)
	ctx := context.Background()
	conv1Messages := []client.Message{
		{ID: "m1", Sender: "8:orgid:a", SenderName: "Ana", Text: "one", Time: "2026-01-01T10:00:00Z", ContentType: "text/html"},
		{ID: "m2", Sender: "8:orgid:b", SenderName: "Bo", Text: "two", Time: "2026-01-01T11:00:00Z"},
		{ID: "m3", Sender: "8:orgid:a", SenderName: "Ana", Text: "three", Time: "2026-01-01T12:00:00Z", RootMessageID: "root1"},
		{ID: "", Sender: "8:orgid:z", Text: "ignored"},
	}
	if err := store.UpsertMessages(ctx, "conv1", conv1Messages); err != nil {
		t.Fatal(err)
	}
	if err := store.UpsertMessages(ctx, "conv2", []client.Message{
		{ID: "m4", ConversationID: "conv2", Sender: "8:orgid:a", SenderName: "Ana", Text: "other", Time: "2026-01-02T10:00:00Z"},
	}); err != nil {
		t.Fatal(err)
	}
	all, err := store.Messages(ctx, app.MessageQuery{ConversationID: "conv1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 || all[0].ID != "m1" || all[1].ID != "m2" || all[2].ID != "m3" {
		t.Fatalf("ordered messages = %+v", all)
	}
	if all[0].ConversationID != "conv1" || all[0].ContentType != "text/html" {
		t.Fatalf("fallback conversation or metadata = %+v", all[0])
	}
	latestTwo, err := store.Messages(ctx, app.MessageQuery{ConversationID: "conv1", Limit: 2})
	if err != nil || len(latestTwo) != 2 || latestTwo[0].ID != "m2" || latestTwo[1].ID != "m3" {
		t.Fatalf("limited messages = %+v err = %v", latestTwo, err)
	}
	fromAna, err := store.Messages(ctx, app.MessageQuery{ConversationID: "conv1", FromMRI: "8:orgid:a"})
	if err != nil || len(fromAna) != 2 || fromAna[0].ID != "m1" || fromAna[1].ID != "m3" {
		t.Fatalf("sender filtered = %+v err = %v", fromAna, err)
	}
	thread, err := store.Messages(ctx, app.MessageQuery{ConversationID: "conv1", ThreadRoot: "root1"})
	if err != nil || len(thread) != 1 || thread[0].ID != "m3" {
		t.Fatalf("thread filtered = %+v err = %v", thread, err)
	}
	across, err := store.Messages(ctx, app.MessageQuery{FromMRI: "8:orgid:a"})
	if err != nil || len(across) != 3 || across[0].ID != "m1" || across[2].ID != "m4" {
		t.Fatalf("cross conversation = %+v err = %v", across, err)
	}
	edit := conv1Messages[0]
	edit.Text = "edited"
	edit.SequenceID = "seq-1"
	if err := store.UpsertMessages(ctx, "conv1", []client.Message{edit}); err != nil {
		t.Fatal(err)
	}
	updated, err := store.Messages(ctx, app.MessageQuery{ConversationID: "conv1", Limit: 1})
	if err != nil || len(updated) != 1 || updated[0].ID != "m3" {
		t.Fatalf("unexpected latest = %+v err = %v", updated, err)
	}
	first, err := store.Messages(ctx, app.MessageQuery{ConversationID: "conv1", Limit: 3})
	if err != nil || len(first) != 3 || first[0].Text != "edited" || first[0].SequenceID != "seq-1" {
		t.Fatalf("edited message = %+v err = %v", first, err)
	}
	if err := store.UpsertMessages(ctx, "conv1", nil); err != nil {
		t.Fatalf("empty upsert: %v", err)
	}
	status, err := store.Status(ctx)
	if err != nil || status.Messages != 4 {
		t.Fatalf("message count = %+v err = %v", status, err)
	}
}
