package sqlite

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
)

func openTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state", "cache", "cache.db")
	store, err := Open(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store, path
}

func TestOpenPermissionsAndMigrations(t *testing.T) {
	store, path := openTestStore(t)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("cache file mode = %o, want 600", info.Mode().Perm())
	}
	dirInfo, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if dirInfo.Mode().Perm() != 0o700 {
		t.Fatalf("cache dir mode = %o, want 700", dirInfo.Mode().Perm())
	}
	var version int
	if err := store.db.QueryRowContext(context.Background(), "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != migrations[len(migrations)-1].version {
		t.Fatalf("schema version = %d, want %d", version, migrations[len(migrations)-1].version)
	}
	if err := store.UpsertConversations(context.Background(), []client.Conversation{{ID: "19:a@thread.v2", Kind: client.ConversationKindChat, Topic: "Persisted"}}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("second close: %v", err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer reopened.Close()
	conversations, err := reopened.Conversations(context.Background(), app.ConversationQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(conversations) != 1 || conversations[0].Topic != "Persisted" {
		t.Fatalf("persisted conversations = %+v", conversations)
	}
	if err := reopened.db.QueryRowContext(context.Background(), "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != migrations[len(migrations)-1].version {
		t.Fatalf("reopened schema version = %d", version)
	}
	if _, err := Open(""); err == nil {
		t.Fatal("expected empty path error")
	}
	var nilStore *Store
	if err := nilStore.Close(); err != nil {
		t.Fatalf("nil close: %v", err)
	}
}

func TestOpenPathWithSpecialCharacters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache dir", "sub?dir", "cache.db")
	store, err := Open(path)
	if err != nil {
		t.Fatalf("open special path: %v", err)
	}
	defer store.Close()
	if err := store.SaveSyncState(context.Background(), app.SyncState{ConversationID: "c1", LastSyncAt: "2026-01-01T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	state, err := store.SyncState(context.Background(), "c1")
	if err != nil || state.LastSyncAt != "2026-01-01T00:00:00Z" {
		t.Fatalf("state = %+v err = %v", state, err)
	}
}

func TestOpenReadOnly(t *testing.T) {
	store, path := openTestStore(t)
	ctx := context.Background()
	if err := store.UpsertConversations(ctx, []client.Conversation{{ID: "conv1", Kind: client.ConversationKindChat, Topic: "Read only"}}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	readOnly, err := OpenReadOnly(path)
	if err != nil {
		t.Fatalf("open read only: %v", err)
	}
	defer readOnly.Close()
	conversations, err := readOnly.Conversations(ctx, app.ConversationQuery{})
	if err != nil || len(conversations) != 1 || conversations[0].Topic != "Read only" {
		t.Fatalf("read only conversations = %+v err=%v", conversations, err)
	}
	if err := readOnly.UpsertConversations(ctx, []client.Conversation{{ID: "conv2", Kind: client.ConversationKindChat}}); err == nil {
		t.Fatal("read only upsert should fail")
	}
	if err := readOnly.Clear(ctx, ""); err == nil {
		t.Fatal("read only clear should fail")
	}

	missing := filepath.Join(t.TempDir(), "missing.db")
	if _, err := OpenReadOnly(missing); !errors.Is(err, app.ErrCacheNotFound) {
		t.Fatalf("missing error = %v", err)
	}

	old := filepath.Join(t.TempDir(), "old.db")
	if err := os.WriteFile(old, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenReadOnly(old); err == nil || !strings.Contains(err.Error(), "run tms sync") {
		t.Fatalf("old schema error = %v", err)
	}
}
