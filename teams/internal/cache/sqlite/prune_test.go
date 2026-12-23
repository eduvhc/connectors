package sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
)

func TestPruneRemovesOldRowsAndKeepsRecentOnes(t *testing.T) {
	store, _ := openTestStore(t)
	ctx := context.Background()
	cutoff := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	conversations := []client.Conversation{
		{ID: "19:old@thread.v2", Kind: client.ConversationKindChat, LastMessage: &client.MessagePreview{ID: "o1", Time: "2026-01-01T00:00:00Z"}},
		{ID: "19:new@thread.v2", Kind: client.ConversationKindChat, LastMessage: &client.MessagePreview{ID: "n1", Time: "2026-03-02T00:00:00Z"}},
	}
	if err := store.UpsertConversations(ctx, conversations); err != nil {
		t.Fatal(err)
	}
	if err := store.UpsertMessages(ctx, "19:old@thread.v2", []client.Message{{ID: "o1", Sender: "8:orgid:old", Time: "2026-01-01T00:00:00Z", Text: "old"}}); err != nil {
		t.Fatal(err)
	}
	if err := store.UpsertMessages(ctx, "19:new@thread.v2", []client.Message{
		{ID: "n0", Sender: "8:orgid:new", Time: "2026-02-01T00:00:00Z", Text: "kept conversation, old message"},
		{ID: "n1", Sender: "8:orgid:new", Time: "2026-03-02T00:00:00Z", Text: "new"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.UpsertPeople(ctx, []client.Person{{MRI: "8:orgid:old", Name: "Old"}, {MRI: "8:orgid:new", Name: "New"}}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveSyncState(ctx, app.SyncState{ConversationID: "19:old@thread.v2", NewestMessageID: "o1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec("UPDATE people SET updated_at = '2025-01-01T00:00:00Z'"); err != nil {
		t.Fatal(err)
	}
	report, err := store.Prune(ctx, cutoff)
	if err != nil {
		t.Fatal(err)
	}
	if report.Messages != 2 || report.Conversations != 1 || report.People != 1 {
		t.Fatalf("report = %+v", report)
	}
	status, _ := store.Status(ctx)
	if status.Messages != 1 || status.Conversations != 1 || status.People != 1 {
		t.Fatalf("status = %+v", status)
	}
	var syncRows int
	if err := store.db.QueryRow("SELECT COUNT(*) FROM sync_state").Scan(&syncRows); err != nil || syncRows != 0 {
		t.Fatalf("sync_state rows = %d, err = %v", syncRows, err)
	}
}

func TestMigrationDropsStoredHTML(t *testing.T) {
	store, _ := openTestStore(t)
	for table, column := range map[string]string{"messages": "content_html", "conversations": "last_message_content"} {
		rows, err := store.db.Query("SELECT name FROM pragma_table_info('" + table + "')")
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				t.Fatal(err)
			}
			if name == column {
				t.Fatalf("%s still has %s", table, column)
			}
		}
		rows.Close()
	}
}

func TestMigrationKeepsRowsFromVersionOne(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.db")
	db, err := sql.Open("sqlite", datasourceName(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range migrations[0].statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO messages (id, conversation_id, content_html, content_text, fetched_at) VALUES ('m1', 'c1', '<b>x</b>', 'x', 'now')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("PRAGMA user_version = 1"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	messages, err := store.Messages(context.Background(), app.MessageQuery{ConversationID: "c1"})
	if err != nil || len(messages) != 1 || messages[0].Text != "x" || messages[0].Content != "" {
		t.Fatalf("messages = %+v, err = %v", messages, err)
	}
}
