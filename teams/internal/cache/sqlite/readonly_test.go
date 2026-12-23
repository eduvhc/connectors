package sqlite

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
)

func TestOpenReadOnlyInReadOnlyDirectory(t *testing.T) {
	store, path := openTestStore(t)
	if err := store.UpsertConversations(context.Background(), []client.Conversation{{ID: "19:a@thread.v2", Kind: client.ConversationKindChat, Topic: "T"}}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(path)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	reader, err := OpenReadOnly(path)
	if err != nil {
		t.Fatalf("read-only open: %v", err)
	}
	defer reader.Close()
	status, err := reader.Status(context.Background())
	if err != nil || status.Conversations != 1 {
		t.Fatalf("status = %+v, err = %v", status, err)
	}
}

func TestOpenReadOnlyNamesTheOlderSide(t *testing.T) {
	store, path := openTestStore(t)
	newest := migrations[len(migrations)-1].version
	for version, want := range map[int]string{newest + 1: "newer than this tms", newest - 1: "older than this tms"} {
		if _, err := store.db.Exec(fmt.Sprintf("PRAGMA user_version = %d", version)); err != nil {
			t.Fatal(err)
		}
		_, err := OpenReadOnly(path)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("version %d: err = %v, want %q", version, err, want)
		}
	}
}

func TestCloseIsSafeFromManyGoroutines(t *testing.T) {
	store, _ := openTestStore(t)
	var group sync.WaitGroup
	for range 8 {
		group.Add(1)
		go func() {
			defer group.Done()
			_ = store.Close()
		}()
	}
	group.Wait()
}

func TestClearReportsFailedCompactionAsWarning(t *testing.T) {
	store, _ := openTestStore(t)
	store.compact = func(context.Context) error { return errors.New("no space") }
	if err := store.UpsertConversations(context.Background(), []client.Conversation{{ID: "19:a@thread.v2", Kind: client.ConversationKindChat}}); err != nil {
		t.Fatal(err)
	}
	err := store.Clear(context.Background(), "")
	if !errors.Is(err, app.ErrNotCompacted) {
		t.Fatalf("err = %v", err)
	}
	status, _ := store.Status(context.Background())
	if status.Conversations != 0 {
		t.Fatalf("rows were not cleared: %+v", status)
	}
}
