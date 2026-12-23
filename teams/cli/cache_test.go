package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
	"github.com/eduvhc/connectors/teams/internal/cache/sqlite"
)

type cliStore struct {
	conversations         []client.Conversation
	messages              []client.Message
	people                []client.Person
	syncStates            map[string]app.SyncState
	status                app.CacheStatus
	conversationQuery     app.ConversationQuery
	messageQuery          app.MessageQuery
	peopleQuery           string
	upsertedConversations []client.Conversation
	upsertedMessages      []client.Message
	upsertedPeople        []client.Person
	conversationCalls     int
	messageCalls          int
	peopleCalls           int
	statusCalls           int
	clearCalls            int
	clearConversation     string
	closeCalls            int
}

var _ app.Store = (*cliStore)(nil)

func (s *cliStore) UpsertConversations(_ context.Context, conversations []client.Conversation) error {
	s.upsertedConversations = append(s.upsertedConversations, conversations...)
	return nil
}

func (s *cliStore) Conversations(_ context.Context, query app.ConversationQuery) ([]client.Conversation, error) {
	s.conversationCalls++
	s.conversationQuery = query
	var result []client.Conversation
	for _, conversation := range s.conversations {
		if query.Kind == "" || conversation.Kind == query.Kind {
			result = append(result, conversation)
		}
	}
	if query.Limit > 0 && len(result) > query.Limit {
		result = result[:query.Limit]
	}
	return result, nil
}

func (s *cliStore) UpsertMessages(_ context.Context, _ string, messages []client.Message) error {
	s.upsertedMessages = append(s.upsertedMessages, messages...)
	return nil
}

func (s *cliStore) Messages(_ context.Context, query app.MessageQuery) ([]client.Message, error) {
	s.messageCalls++
	s.messageQuery = query
	var result []client.Message
	for _, message := range s.messages {
		if query.ConversationID != "" && message.ConversationID != query.ConversationID {
			continue
		}
		if query.ThreadRoot != "" && message.RootMessageID != query.ThreadRoot {
			continue
		}
		if query.FromMRI != "" && message.Sender != query.FromMRI {
			continue
		}
		result = append(result, message)
	}
	if query.Limit > 0 && len(result) > query.Limit {
		result = result[len(result)-query.Limit:]
	}
	return result, nil
}

func (s *cliStore) UpsertPeople(_ context.Context, people []client.Person) error {
	s.upsertedPeople = append(s.upsertedPeople, people...)
	return nil
}

func (s *cliStore) People(_ context.Context, query string) ([]client.Person, error) {
	s.peopleCalls++
	s.peopleQuery = query
	lowered := strings.ToLower(query)
	var result []client.Person
	for _, person := range s.people {
		matches := strings.EqualFold(person.Email, query) || strings.HasPrefix(strings.ToLower(person.Name), lowered)
		if strings.HasPrefix(query, "8:") {
			matches = person.MRI == query
		}
		if matches {
			result = append(result, person)
		}
	}
	slices.SortFunc(result, func(a, b client.Person) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return result, nil
}

func (s *cliStore) SyncState(_ context.Context, conversationID string) (app.SyncState, error) {
	if state, ok := s.syncStates[conversationID]; ok {
		return state, nil
	}
	return app.SyncState{ConversationID: conversationID}, nil
}

func (s *cliStore) SaveSyncState(_ context.Context, state app.SyncState) error {
	if s.syncStates == nil {
		s.syncStates = map[string]app.SyncState{}
	}
	s.syncStates[state.ConversationID] = state
	return nil
}

func (s *cliStore) Status(context.Context) (app.CacheStatus, error) {
	s.statusCalls++
	return s.status, nil
}

func (s *cliStore) Clear(_ context.Context, conversationID string) error {
	s.clearCalls++
	s.clearConversation = conversationID
	return nil
}

func (s *cliStore) Close() error {
	s.closeCalls++
	return nil
}

type cliHarness struct {
	app         *App
	out         bytes.Buffer
	err         bytes.Buffer
	storeCalls  int
	clientCalls int
}

func newHarness(backend *fakeBackend, store app.Store) *cliHarness {
	harness := &cliHarness{}
	harness.app = NewApp("test", &harness.out, &harness.err)
	harness.app.client = func(client.Config) Backend {
		harness.clientCalls++
		return backend
	}
	open := func(client.Config) (app.Store, error) {
		harness.storeCalls++
		if store == nil {
			return nil, errors.New("unexpected cache access")
		}
		return store, nil
	}
	harness.app.openStore = open
	harness.app.openReadStore = open
	return harness
}

func (h *cliHarness) run(args ...string) int {
	h.out.Reset()
	h.err.Reset()
	return h.app.Run(context.Background(), args)
}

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

func TestChatsCachedFlagAndRemoteDefault(t *testing.T) {
	backend := &fakeBackend{
		chats: []client.Conversation{{ID: "chat-remote", Kind: client.ConversationKindChat, Topic: "Remote"}},
	}
	store := &cliStore{
		conversations: []client.Conversation{
			{ID: "chat-cached", Kind: client.ConversationKindChat, Topic: "Cached"},
			{ID: "channel-cached", Kind: client.ConversationKindChannel, Topic: "Channel"},
		},
	}

	remote := newHarness(backend, nil)
	if code := remote.run("chats", "--json", "-n", "3"); code != 0 {
		t.Fatalf("remote chats failed: %d %s", code, remote.err.String())
	}
	if !strings.Contains(remote.out.String(), "chat-remote") || remote.storeCalls != 0 || backend.chatCalls != 1 {
		t.Fatalf("remote chats output=%s storeCalls=%d chatCalls=%d", remote.out.String(), remote.storeCalls, backend.chatCalls)
	}

	cached := newHarness(backend, store)
	if code := cached.run("chats", "--cached", "--json", "-n", "2"); code != 0 {
		t.Fatalf("cached chats failed: %d %s", code, cached.err.String())
	}
	if !strings.Contains(cached.out.String(), "chat-cached") || strings.Contains(cached.out.String(), "channel-cached") {
		t.Fatalf("cached chats output = %s", cached.out.String())
	}
	if cached.clientCalls != 0 || cached.storeCalls != 1 || store.closeCalls != 1 {
		t.Fatalf("cached calls client=%d store=%d close=%d", cached.clientCalls, cached.storeCalls, store.closeCalls)
	}
	if store.conversationQuery != (app.ConversationQuery{Kind: client.ConversationKindChat, Limit: 2}) {
		t.Fatalf("stored conversation query = %+v", store.conversationQuery)
	}
	if code := cached.run("chats", "--cached", "extra"); code != 2 {
		t.Fatalf("chats with positional args = %d", code)
	}
}

func TestCachedMessagesFilterAndPersonResolution(t *testing.T) {
	backend := &fakeBackend{}
	store := &cliStore{
		messages: []client.Message{
			{ID: "m1", ConversationID: "conv1", Sender: "8:orgid:1", SenderName: "Rui Gaspar", Text: "hello", Time: "2026-01-01T10:00:00Z"},
			{ID: "m2", ConversationID: "conv1", Sender: "8:orgid:2", SenderName: "Rui Silva", Text: "other", Time: "2026-01-01T11:00:00Z"},
		},
		people: []client.Person{
			{MRI: "8:orgid:1", Name: "Rui Gaspar", Email: "rui.gaspar@example.com"},
			{MRI: "8:orgid:2", Name: "Rui Silva", Email: "rui.silva@example.com"},
		},
	}
	harness := newHarness(backend, store)
	if code := harness.run("messages", "conv1", "--cached", "--from", "Rui Gaspar", "-n", "5", "--json"); code != 0 {
		t.Fatalf("cached filtered messages failed: %d %s", code, harness.err.String())
	}
	if !strings.Contains(harness.out.String(), "hello") || strings.Contains(harness.out.String(), "other") {
		t.Fatalf("filtered output = %s", harness.out.String())
	}
	if store.messageQuery != (app.MessageQuery{ConversationID: "conv1", FromMRI: "8:orgid:1", Limit: 5}) {
		t.Fatalf("message query = %+v", store.messageQuery)
	}
	if harness.clientCalls != 0 || harness.storeCalls != 1 || store.closeCalls != 1 {
		t.Fatalf("cached message calls client=%d store=%d close=%d", harness.clientCalls, harness.storeCalls, store.closeCalls)
	}

	if code := harness.run("messages", "conv1", "--cached", "--from", "Rui", "-n", "5"); code != 1 {
		t.Fatalf("ambiguous cached filter = %d", code)
	}
	if !strings.Contains(harness.err.String(), "More than one person matches") || !strings.Contains(harness.err.String(), "Rui Gaspar") || !strings.Contains(harness.err.String(), "Rui Silva") {
		t.Fatalf("ambiguous output = %s", harness.err.String())
	}
	messageCalls := store.messageCalls
	peopleCalls := store.peopleCalls
	if code := harness.run("messages", "conv1", "--cached", "--from", "8:orgid:1", "--thread", "root1", "--json"); code != 0 {
		t.Fatalf("cached direct MRI failed: %d %s", code, harness.err.String())
	}
	if store.peopleCalls != peopleCalls {
		t.Fatal("direct MRI should not query cached people")
	}
	if store.messageCalls != messageCalls+1 || store.messageQuery.FromMRI != "8:orgid:1" || store.messageQuery.ThreadRoot != "root1" {
		t.Fatalf("updated message query = %+v calls %d", store.messageQuery, store.messageCalls)
	}
}

func TestPeopleFindRemoteAndCached(t *testing.T) {
	backend := &fakeBackend{people: []client.Person{{MRI: "8:orgid:remote", Name: "Remote Person"}}}
	store := &cliStore{people: []client.Person{
		{MRI: "8:orgid:1", Name: "Rui Gaspar", Email: "rui.gaspar@example.com"},
		{MRI: "8:orgid:2", Name: "Rui Silva", Email: "rui.silva@example.com"},
	}}

	remote := newHarness(backend, nil)
	if code := remote.run("people", "find", "Rui", "--json"); code != 0 {
		t.Fatalf("remote people find failed: %d %s", code, remote.err.String())
	}
	if !strings.Contains(remote.out.String(), "8:orgid:remote") || backend.peopleCalls != 1 || remote.storeCalls != 0 {
		t.Fatalf("remote people output=%s calls=%d store=%d", remote.out.String(), backend.peopleCalls, remote.storeCalls)
	}

	cached := newHarness(backend, store)
	if code := cached.run("people", "find", "Rui", "--cached", "--json"); code != 0 {
		t.Fatalf("cached people find failed: %d %s", code, cached.err.String())
	}
	if !strings.Contains(cached.out.String(), "8:orgid:1") || !strings.Contains(cached.out.String(), "8:orgid:2") {
		t.Fatalf("cached people output = %s", cached.out.String())
	}
	if cached.clientCalls != 0 || backend.peopleCalls != 1 || store.peopleQuery != "Rui" {
		t.Fatalf("cached people calls client=%d sourceCalls=%d query=%q", cached.clientCalls, backend.peopleCalls, store.peopleQuery)
	}
}

func TestSyncCommandAndPartialFailure(t *testing.T) {
	backend := &fakeBackend{
		conversations: []client.Conversation{
			{ID: "conv1", Kind: client.ConversationKindChat, Topic: "Chat"},
			{ID: "conv2", Kind: client.ConversationKindChannel, Topic: "Channel"},
		},
		results: map[string]client.MessageResult{
			"conv1": {Messages: []client.Message{{ID: "m1", Sender: "8:orgid:a", SenderName: "Ana"}}},
			"conv2": {Messages: []client.Message{{ID: "m2", Sender: "8:orgid:b", SenderName: "Bo"}}},
		},
	}
	store := &cliStore{}
	harness := newHarness(backend, store)
	if code := harness.run("sync", "--json", "--limit", "4", "--messages", "7"); code != 0 {
		t.Fatalf("sync failed: %d %s", code, harness.err.String())
	}
	var report app.SyncReport
	if err := json.Unmarshal(harness.out.Bytes(), &report); err != nil {
		t.Fatalf("sync output not json: %v %s", err, harness.out.String())
	}
	if report.Conversations != 2 || report.Messages != 2 || report.People != 2 || len(report.Errors) != 0 {
		t.Fatalf("sync report = %+v", report)
	}
	if backend.conversationCalls != 1 || backend.queryCalls != 2 || backend.lastQuery.Limit != 7 {
		t.Fatalf("sync calls conversations=%d queries=%d lastQuery=%+v", backend.conversationCalls, backend.queryCalls, backend.lastQuery)
	}
	if len(store.upsertedConversations) != 2 || len(store.upsertedMessages) != 2 || len(store.upsertedPeople) != 2 {
		t.Fatalf("stored upserts conversations=%d messages=%d people=%d", len(store.upsertedConversations), len(store.upsertedMessages), len(store.upsertedPeople))
	}
	if state := store.syncStates["conv1"]; state.NewestMessageID != "m1" || state.LastSyncAt == "" {
		t.Fatalf("sync state = %+v", state)
	}
	if store.closeCalls != 1 {
		t.Fatalf("store not closed: %d", store.closeCalls)
	}

	backend.conversations = []client.Conversation{
		{ID: "conv1", Kind: client.ConversationKindChat},
		{ID: "conv2", Kind: client.ConversationKindChannel},
	}
	backend.results = map[string]client.MessageResult{
		"conv2": {Messages: []client.Message{{ID: "m2", Sender: "8:orgid:b", SenderName: "Bo"}}},
	}
	backend.messageErrors = map[string]error{"conv1": errors.New("boom")}
	failureStore := &cliStore{}
	failure := newHarness(backend, failureStore)
	if code := failure.run("sync", "--json"); code != 1 {
		t.Fatalf("partial sync code = %d out=%s err=%s", code, failure.out.String(), failure.err.String())
	}
	if !strings.Contains(failure.err.String(), "conv1") || !strings.Contains(failure.err.String(), "boom") {
		t.Fatalf("partial sync stderr = %s", failure.err.String())
	}
	var failedReport app.SyncReport
	if err := json.Unmarshal(failure.out.Bytes(), &failedReport); err != nil {
		t.Fatalf("partial sync json: %v %s", err, failure.out.String())
	}
	if len(failedReport.Errors) != 1 || failedReport.Errors[0].ConversationID != "conv1" {
		t.Fatalf("partial report = %+v", failedReport)
	}

	backend.messageErrors = nil
	backend.results = map[string]client.MessageResult{"19:abc@thread.tacv2": {Messages: []client.Message{{ID: "m3"}}}}
	singleStore := &cliStore{}
	single := newHarness(backend, singleStore)
	link := "https://teams.microsoft.com/l/message/19%3Aabc%40thread.tacv2/123"
	if code := single.run("sync", "--conversation", link, "--json"); code != 0 {
		t.Fatalf("single sync failed: %d %s", code, single.err.String())
	}
	if backend.lastConversationID != "19:abc@thread.tacv2" || singleStore.syncStates["19:abc@thread.tacv2"].NewestMessageID != "m3" {
		t.Fatalf("single sync conversation=%q state=%+v", backend.lastConversationID, singleStore.syncStates["19:abc@thread.tacv2"])
	}

	humanStore := &cliStore{}
	humanBackend := &fakeBackend{
		conversations: []client.Conversation{{ID: "conv1", Kind: client.ConversationKindChat}},
		results:       map[string]client.MessageResult{"conv1": {Messages: []client.Message{{ID: "m1", Sender: "8:orgid:a", SenderName: "Ana"}}}},
	}
	human := newHarness(humanBackend, humanStore)
	if code := human.run("sync"); code != 0 || !strings.Contains(human.out.String(), "Synced 1 conversations, 1 messages, 1 people.") {
		t.Fatalf("human sync = %d out=%s err=%s", code, human.out.String(), human.err.String())
	}
	if code := human.run("sync", "extra"); code != 2 {
		t.Fatalf("sync positional args = %d", code)
	}
	if code := human.run("sync", "--limit", "0"); code != 2 {
		t.Fatalf("sync invalid limit = %d", code)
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
