package sqlite

import (
	"context"
	"testing"

	"github.com/eduvhc/connectors/teams/internal/app"
)

func TestSyncStateSaveAndRead(t *testing.T) {
	store, _ := openTestStore(t)
	ctx := context.Background()
	state, err := store.SyncState(ctx, "conv1")
	if err != nil || state.ConversationID != "conv1" || state.NewestMessageID != "" {
		t.Fatalf("default state = %+v err = %v", state, err)
	}
	first := app.SyncState{ConversationID: "conv1", NewestMessageID: "m1", LastSyncAt: "2026-01-01T10:00:00Z"}
	if err := store.SaveSyncState(ctx, first); err != nil {
		t.Fatal(err)
	}
	state, err = store.SyncState(ctx, "conv1")
	if err != nil || state != first {
		t.Fatalf("saved state = %+v err = %v", state, err)
	}
	second := app.SyncState{ConversationID: "conv1", NewestMessageID: "m2", LastSyncAt: "2026-01-02T10:00:00Z", LastError: "boom"}
	if err := store.SaveSyncState(ctx, second); err != nil {
		t.Fatal(err)
	}
	state, err = store.SyncState(ctx, "conv1")
	if err != nil || state != second {
		t.Fatalf("updated state = %+v err = %v", state, err)
	}
}
