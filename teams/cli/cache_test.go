package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
	"github.com/eduvhc/connectors/teams/internal/cache/sqlite"
)

func TestCachePath(t *testing.T) {
	t.Setenv(cacheDirEnv, "")
	cfg := client.Config{DataDir: "/data/state"}
	if got, want := cachePath(cfg), filepath.Join("/data/state", "cache", "cache.db"); got != want {
		t.Fatalf("default cache path = %q, want %q", got, want)
	}
	t.Setenv(cacheDirEnv, "/custom/cache")
	if got, want := cachePath(cfg), filepath.Join("/custom/cache", "cache.db"); got != want {
		t.Fatalf("override cache path = %q, want %q", got, want)
	}
}

func TestCacheStatusAndClear(t *testing.T) {
	store := &cliStore{
		status: app.CacheStatus{Path: "/tmp/cache.db", Conversations: 2, Messages: 5, People: 1},
	}
	harness := newHarness(&fakeBackend{}, store)
	if code := harness.run("cache", "status", "--json"); code != 0 {
		t.Fatalf("cache status failed: %d %s", code, harness.err.String())
	}
	var status app.CacheStatus
	if err := json.Unmarshal(harness.out.Bytes(), &status); err != nil {
		t.Fatalf("cache status json: %v %s", err, harness.out.String())
	}
	if status != store.status || store.statusCalls != 1 || harness.clientCalls != 0 || store.closeCalls != 1 {
		t.Fatalf("status=%+v calls=%d client=%d close=%d", status, store.statusCalls, harness.clientCalls, store.closeCalls)
	}
	if code := harness.run("cache", "status"); code != 0 || !strings.Contains(harness.out.String(), "Messages: 5") {
		t.Fatalf("human cache status = %d out=%s", code, harness.out.String())
	}
	if code := harness.run("cache", "clear", "--json"); code != 0 {
		t.Fatalf("cache clear failed: %d %s", code, harness.err.String())
	}
	if store.clearCalls != 1 || store.clearConversation != "" || !strings.Contains(harness.out.String(), `"cleared": true`) {
		t.Fatalf("clear calls=%d conversation=%q out=%s", store.clearCalls, store.clearConversation, harness.out.String())
	}
	link := "https://teams.microsoft.com/l/message/19%3Aabc%40thread.tacv2/123"
	if code := harness.run("cache", "clear", "--conversation", link, "--json"); code != 0 {
		t.Fatalf("conversation clear failed: %d %s", code, harness.err.String())
	}
	if store.clearConversation != "19:abc@thread.tacv2" || !strings.Contains(harness.out.String(), `"conversationId": "19:abc@thread.tacv2"`) {
		t.Fatalf("conversation clear = %q out=%s", store.clearConversation, harness.out.String())
	}
	if code := harness.run("cache"); code != 2 {
		t.Fatalf("cache without subcommand = %d", code)
	}
	if code := harness.run("cache", "nope"); code != 2 {
		t.Fatalf("cache unknown subcommand = %d", code)
	}
	if code := harness.run("cache", "clear", "extra"); code != 2 {
		t.Fatalf("cache clear positional args = %d", code)
	}
}

func TestSyncAndCachedReadsWithSQLite(t *testing.T) {
	t.Setenv(app.RetentionEnv, "0")
	backend := &fakeBackend{
		conversations: []client.Conversation{{ID: "conv1", Kind: client.ConversationKindChat, Topic: "Team chat"}},
		results: map[string]client.MessageResult{
			"conv1": {Messages: []client.Message{
				{ID: "m1", Sender: "8:orgid:a", SenderName: "Ana", Text: "ana message", Time: "2026-01-01T10:00:00Z"},
				{ID: "m2", Sender: "8:orgid:r", SenderName: "Rui Gaspar", Text: "rui message", Time: "2026-01-01T11:00:00Z"},
			}},
		},
	}
	harness := newHarness(backend, nil)
	path := filepath.Join(t.TempDir(), "state", "cache", "cache.db")
	harness.app.openStore = func(client.Config) (app.Store, error) {
		return sqlite.Open(path)
	}
	harness.app.openReadStore = func(client.Config) (app.Store, error) {
		return sqlite.OpenReadOnly(path)
	}
	if code := harness.run("sync", "--json"); code != 0 {
		t.Fatalf("sqlite sync failed: %d %s", code, harness.err.String())
	}
	harness.clientCalls = 0
	if code := harness.run("chats", "--cached", "--json"); code != 0 || !strings.Contains(harness.out.String(), "Team chat") {
		t.Fatalf("sqlite cached chats = %d out=%s err=%s", code, harness.out.String(), harness.err.String())
	}
	if code := harness.run("messages", "conv1", "--cached", "--from", "Rui", "--json"); code != 0 {
		t.Fatalf("sqlite cached filtered messages = %d out=%s err=%s", code, harness.out.String(), harness.err.String())
	}
	if !strings.Contains(harness.out.String(), "rui message") || strings.Contains(harness.out.String(), "ana message") {
		t.Fatalf("sqlite filtered output = %s", harness.out.String())
	}
	if harness.clientCalls != 0 {
		t.Fatalf("cached reads created remote client: %d", harness.clientCalls)
	}
	if code := harness.run("cache", "clear", "--json"); code != 0 {
		t.Fatalf("sqlite cache clear failed: %d %s", code, harness.err.String())
	}
	if code := harness.run("cache", "status", "--json"); code != 0 || !strings.Contains(harness.out.String(), `"messages": 0`) {
		t.Fatalf("sqlite cache status after clear = %d out=%s err=%s", code, harness.out.String(), harness.err.String())
	}
}
