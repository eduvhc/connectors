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

func TestPeopleUpsertQueryAndMerge(t *testing.T) {
	store, _ := openTestStore(t)
	ctx := context.Background()
	if err := store.UpsertPeople(ctx, []client.Person{
		{MRI: "8:orgid:2", Name: "Rui Silva", Email: "rui.silva@example.com"},
		{MRI: "8:orgid:1", Name: "Rui Gaspar", Email: "rui.gaspar@example.com", JobTitle: "Engineer", Department: "Platform"},
		{MRI: "", Name: "Ignored"},
	}); err != nil {
		t.Fatal(err)
	}
	people, err := store.People(ctx, "Rui")
	if err != nil || len(people) != 2 || people[0].Name != "Rui Gaspar" || people[1].Name != "Rui Silva" {
		t.Fatalf("prefix query = %+v err = %v", people, err)
	}
	people, err = store.People(ctx, "rui")
	if err != nil || len(people) != 2 {
		t.Fatalf("case insensitive query = %+v err = %v", people, err)
	}
	person, err := store.People(ctx, "8:orgid:1")
	if err != nil || len(person) != 1 || person[0].Email != "rui.gaspar@example.com" {
		t.Fatalf("mri query = %+v err = %v", person, err)
	}
	person, err = store.People(ctx, "rui.silva@example.com")
	if err != nil || len(person) != 1 || person[0].MRI != "8:orgid:2" {
		t.Fatalf("email query = %+v err = %v", person, err)
	}
	people, err = store.People(ctx, "%")
	if err != nil || len(people) != 0 {
		t.Fatalf("wildcard query should be escaped: %+v err = %v", people, err)
	}
	people, err = store.People(ctx, "Ana_")
	if err != nil || len(people) != 0 {
		t.Fatalf("underscore query should be escaped: %+v err = %v", people, err)
	}
	people, err = store.People(ctx, "")
	if err != nil || len(people) != 0 {
		t.Fatalf("empty query = %+v err = %v", people, err)
	}
	if err := store.UpsertPeople(ctx, []client.Person{{MRI: "8:orgid:1"}}); err != nil {
		t.Fatal(err)
	}
	person, err = store.People(ctx, "8:orgid:1")
	if err != nil || len(person) != 1 || person[0].Name != "Rui Gaspar" || person[0].Email != "rui.gaspar@example.com" || person[0].JobTitle != "Engineer" || person[0].Department != "Platform" {
		t.Fatalf("merge should preserve populated fields: %+v err = %v", person, err)
	}
	if err := store.UpsertPeople(ctx, nil); err != nil {
		t.Fatalf("empty upsert: %v", err)
	}
}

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
