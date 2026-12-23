package mcp_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/eduvhc/connectors/kit/mcpserver"
	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
	"github.com/eduvhc/connectors/teams/internal/cache/sqlite"
	servermcp "github.com/eduvhc/connectors/teams/mcp"
)

type fakeBackend struct {
	auth               client.AuthStatus
	chats              []client.Conversation
	conversations      []client.Conversation
	channels           []client.Channel
	messageResult      client.MessageResult
	messageErr         error
	messageErrors      map[string]error
	calendarEvents     []client.CalendarEvent
	calendarErr        error
	presence           *client.PresenceStatus
	presenceErr        error
	people             []client.Person
	person             client.Person
	resolveErr         error
	chatLimits         []int
	conversationLimit  int
	queryConversations []string
	messageQueries     []client.MessageQuery
	calendarOptions    []client.CalendarOptions
	peopleCalls        int
	resolveQueries     []string
}

func (f *fakeBackend) AuthStatus(context.Context) client.AuthStatus { return f.auth }
func (f *fakeBackend) Chats(_ context.Context, limit int) ([]client.Conversation, error) {
	f.chatLimits = append(f.chatLimits, limit)
	return f.chats, nil
}
func (f *fakeBackend) Conversations(_ context.Context, limit int) ([]client.Conversation, error) {
	f.conversationLimit = limit
	return f.conversations, nil
}
func (f *fakeBackend) Channels(context.Context) ([]client.Channel, error) { return f.channels, nil }
func (f *fakeBackend) QueryMessages(_ context.Context, conversationID string, query client.MessageQuery) (client.MessageResult, error) {
	f.queryConversations = append(f.queryConversations, conversationID)
	f.messageQueries = append(f.messageQueries, query)
	if err := f.messageErrors[conversationID]; err != nil {
		return client.MessageResult{}, err
	}
	return f.messageResult, f.messageErr
}
func (f *fakeBackend) Calendar(_ context.Context, options client.CalendarOptions) ([]client.CalendarEvent, error) {
	f.calendarOptions = append(f.calendarOptions, options)
	return f.calendarEvents, f.calendarErr
}
func (f *fakeBackend) Presence(context.Context) (*client.PresenceStatus, error) {
	return f.presence, f.presenceErr
}
func (f *fakeBackend) SearchPeople(_ context.Context, _ string) ([]client.Person, error) {
	f.peopleCalls++
	return f.people, nil
}
func (f *fakeBackend) ResolvePerson(_ context.Context, query string) (client.Person, error) {
	f.resolveQueries = append(f.resolveQueries, query)
	if f.resolveErr != nil {
		return client.Person{}, f.resolveErr
	}
	return f.person, nil
}

type testServer struct {
	server *mcpserver.Server
	sdk    *sdk.ClientSession
	fake   *fakeBackend
	path   string
	cfg    client.Config
}

type bearerTransport struct {
	token string
}

func (b bearerTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	clone.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(clone)
}

func newTestServer(t *testing.T, fake *fakeBackend) *testServer {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state", "cache", "cache.db")
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	cfg := client.DefaultConfig()
	cfg.DataDir = filepath.Dir(filepath.Dir(path))
	cfg.TimeZone = "Europe/Lisbon"
	cfg.Now = func() time.Time { return now }
	server := servermcp.NewServer(servermcp.Options{
		Version:       "test",
		Config:        func() client.Config { return cfg },
		Client:        func(client.Config) servermcp.Backend { return fake },
		OpenStore:     func(client.Config) (app.Store, error) { return sqlite.Open(path) },
		OpenReadStore: func(client.Config) (app.Store, error) { return sqlite.OpenReadOnly(path) },
		SafeError:     servermcp.SafeError,
	})
	t.Setenv("TMS_MCP_TEST_TOKEN", "secret-token")
	handler, err := server.HTTPHandler(mcpserver.HTTPOptions{TokenEnv: "TMS_MCP_TEST_TOKEN"})
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(handler)
	t.Cleanup(httpServer.Close)
	client := sdk.NewClient(&sdk.Implementation{Name: "test-client", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &sdk.StreamableClientTransport{
		Endpoint:             httpServer.URL + "/mcp",
		HTTPClient:           &http.Client{Transport: bearerTransport{token: "secret-token"}},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return &testServer{server: server, sdk: session, fake: fake, path: path, cfg: cfg}
}

func (s *testServer) call(t *testing.T, name string, arguments map[string]any) (string, bool) {
	t.Helper()
	result, err := s.sdk.CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		t.Fatal(err)
	}
	var parts []string
	for _, content := range result.Content {
		if text, ok := content.(*sdk.TextContent); ok {
			parts = append(parts, text.Text)
		}
	}
	return strings.Join(parts, "\n"), result.IsError
}

func decode[T any](t *testing.T, text string) T {
	t.Helper()
	var value T
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		t.Fatalf("decode %q: %v", text, err)
	}
	return value
}

func TestToolCatalogIsReadOnly(t *testing.T) {
	harness := newTestServer(t, &fakeBackend{})
	expected := map[string]string{
		"status":       "tms auth status",
		"chats":        "tms chats",
		"channels":     "tms channels",
		"messages":     "tms messages",
		"people":       "tms people find",
		"calendar":     "tms calendar",
		"presence":     "tms presence status",
		"sync":         "tms sync",
		"cache_status": "tms cache status",
	}
	listed, err := harness.sdk.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.Tools) != len(expected) {
		t.Fatalf("tools = %d, want %d", len(listed.Tools), len(expected))
	}
	seen := map[string]bool{}
	for _, tool := range listed.Tools {
		seen[tool.Name] = true
		if _, ok := expected[tool.Name]; !ok {
			t.Fatalf("unexpected tool %q", tool.Name)
		}
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint || tool.Annotations.OpenWorldHint == nil || !*tool.Annotations.OpenWorldHint {
			t.Fatalf("%s annotations = %+v", tool.Name, tool.Annotations)
		}
		if tool.Description == "" || strings.Contains(tool.Description, "\n") {
			t.Fatalf("%s description = %q", tool.Name, tool.Description)
		}
	}
	for name := range expected {
		if !seen[name] {
			t.Fatalf("missing tool %q", name)
		}
	}
	for _, spec := range harness.server.Tools() {
		if expected[spec.Name] != spec.Source {
			t.Fatalf("%s source = %q, want %q", spec.Name, spec.Source, expected[spec.Name])
		}
	}
}

func TestStatusAndPresence(t *testing.T) {
	fake := &fakeBackend{
		auth: client.AuthStatus{SignedIn: true, User: "me@example.com", AuthzOK: true, Region: "emea"},
		presence: &client.PresenceStatus{
			Availability: "Available",
			Activity:     "Available",
			OutOfOffice:  false,
		},
	}
	harness := newTestServer(t, fake)
	text, isError := harness.call(t, "status", nil)
	if isError {
		t.Fatalf("status error: %s", text)
	}
	status := decode[client.AuthStatus](t, text)
	if !status.SignedIn || status.User != "me@example.com" || !status.AuthzOK {
		t.Fatalf("status = %+v", status)
	}
	text, isError = harness.call(t, "presence", nil)
	if isError {
		t.Fatalf("presence error: %s", text)
	}
	presence := decode[map[string]any](t, text)
	if presence["availability"] != "Available" || presence["activity"] != "Available" {
		t.Fatalf("presence = %+v", presence)
	}
}

func TestChatsChannelsAndPeople(t *testing.T) {
	longPreview := strings.Repeat("x", 200)
	fake := &fakeBackend{
		chats: []client.Conversation{
			{ID: "chat1", Kind: "chat", Topic: "Alpha", LastMessage: &client.MessagePreview{Time: "2026-01-01T10:00:00Z", Text: longPreview}},
			{ID: "chat2", Kind: "chat", Members: []string{"Bob", "Ana"}},
		},
		channels: []client.Channel{
			{ID: "c1", TeamName: "Alpha", DisplayName: "General", MembershipType: "standard"},
			{ID: "c2", TeamName: "Beta", DisplayName: "Projects", MembershipType: "private"},
		},
		people: func() []client.Person {
			people := make([]client.Person, 15)
			for index := range people {
				people[index] = client.Person{MRI: "8:orgid:" + string(rune('a'+index)), Name: "Rui Person"}
			}
			return people
		}(),
	}
	harness := newTestServer(t, fake)
	text, isError := harness.call(t, "chats", map[string]any{})
	if isError {
		t.Fatalf("chats error: %s", text)
	}
	chats := decode[map[string]any](t, text)
	items, _ := chats["chats"].([]any)
	if len(items) != 2 || fake.chatLimits[len(fake.chatLimits)-1] != 10 {
		t.Fatalf("chats = %s limits=%v", text, fake.chatLimits)
	}
	first := items[0].(map[string]any)
	if first["name"] != "Alpha" || len([]rune(first["lastMessagePreview"].(string))) > 120 {
		t.Fatalf("first chat = %+v", first)
	}
	second := items[1].(map[string]any)
	if second["name"] != "Bob, Ana" {
		t.Fatalf("second chat = %+v", second)
	}
	_, _ = harness.call(t, "chats", map[string]any{"limit": "99"})
	if fake.chatLimits[len(fake.chatLimits)-1] != 50 {
		t.Fatalf("chat cap = %v", fake.chatLimits)
	}

	text, isError = harness.call(t, "channels", map[string]any{"filter": "proj"})
	if isError {
		t.Fatalf("channels error: %s", text)
	}
	channels := decode[map[string]any](t, text)
	channelItems, _ := channels["channels"].([]any)
	if len(channelItems) != 1 || channelItems[0].(map[string]any)["id"] != "c2" {
		t.Fatalf("channels = %s", text)
	}

	text, isError = harness.call(t, "people", map[string]any{"query": "Rui"})
	if isError {
		t.Fatalf("people error: %s", text)
	}
	people := decode[map[string]any](t, text)
	peopleItems, _ := people["people"].([]any)
	if len(peopleItems) != 10 || people["truncated"] != true || fake.peopleCalls != 1 {
		t.Fatalf("people = %s calls=%d", text, fake.peopleCalls)
	}
	text, isError = harness.call(t, "people", map[string]any{})
	if !isError || !strings.Contains(text, "query") {
		t.Fatalf("missing query = %v %s", isError, text)
	}
}

func TestMessagesTrimsDefaultsAndErrors(t *testing.T) {
	fake := &fakeBackend{
		person: client.Person{MRI: "8:orgid:1", Name: "Rui"},
		messageResult: client.MessageResult{Messages: []client.Message{
			{ID: "m1", SenderName: "Ana", Text: "hello\n> quoted\n--\nsignature", Time: "2026-07-01T10:00:00Z", ReplyCount: 2},
			{ID: "m2", SenderName: "Bo", Text: "plain", Time: "2026-07-01T11:00:00Z"},
		}},
	}
	harness := newTestServer(t, fake)
	text, isError := harness.call(t, "messages", map[string]any{})
	if !isError || !strings.Contains(text, "conversation") {
		t.Fatalf("missing conversation = %v %s", isError, text)
	}
	link := "https://teams.microsoft.com/l/message/19%3Aabc%40thread.tacv2/123"
	text, isError = harness.call(t, "messages", map[string]any{
		"conversation": link,
		"limit":        "5",
		"from":         "Rui",
		"thread":       "root",
	})
	if isError {
		t.Fatalf("messages error: %s", text)
	}
	output := decode[map[string]any](t, text)
	items, _ := output["messages"].([]any)
	if len(items) != 2 {
		t.Fatalf("messages = %s", text)
	}
	first := items[0].(map[string]any)
	if first["text"] != "hello" || first["time"] != "2026-07-01T11:00:00+01:00" || first["replyCount"] != float64(2) {
		t.Fatalf("first message = %+v", first)
	}
	query := fake.messageQueries[len(fake.messageQueries)-1]
	if fake.queryConversations[len(fake.queryConversations)-1] != "19:abc@thread.tacv2" || query.Limit != 5 || query.FromMRI != "8:orgid:1" || query.ThreadRoot != "root" {
		t.Fatalf("message query = %+v conversation=%s", query, fake.queryConversations[len(fake.queryConversations)-1])
	}
	if len(fake.resolveQueries) != 1 || fake.resolveQueries[0] != "Rui" {
		t.Fatalf("resolve queries = %v", fake.resolveQueries)
	}

	fake.messageQueries = nil
	_, isError = harness.call(t, "messages", map[string]any{"conversation": "conv1"})
	if isError || fake.messageQueries[len(fake.messageQueries)-1].Limit != 20 {
		t.Fatalf("default message limit query=%+v isError=%v", fake.messageQueries, isError)
	}
	_, isError = harness.call(t, "messages", map[string]any{"conversation": "conv1", "limit": 99})
	if isError || fake.messageQueries[len(fake.messageQueries)-1].Limit != 50 {
		t.Fatalf("message cap query=%+v isError=%v", fake.messageQueries, isError)
	}

	fake.messageResult = client.MessageResult{Messages: []client.Message{{ID: "m1", Text: "x"}}, Scanned: 7, Truncated: true}
	text, isError = harness.call(t, "messages", map[string]any{"conversation": "conv1"})
	if isError {
		t.Fatalf("truncated messages error: %s", text)
	}
	truncated := decode[map[string]any](t, text)
	if truncated["truncated"] != true || !strings.Contains(truncated["hint"].(string), "7") {
		t.Fatalf("truncated messages = %s", text)
	}

	bigMessages := make([]client.Message, 6)
	for index := range bigMessages {
		bigMessages[index] = client.Message{ID: "big", Text: strings.Repeat("z", 5000), Time: "2026-07-01T10:00:00Z"}
	}
	fake.messageResult = client.MessageResult{Messages: bigMessages}
	text, isError = harness.call(t, "messages", map[string]any{"conversation": "conv1"})
	if isError {
		t.Fatalf("large messages error: %s", text)
	}
	large := decode[map[string]any](t, text)
	largeItems, _ := large["messages"].([]any)
	if large["truncated"] != true || len(largeItems) >= len(bigMessages) || len(text) > 16*1024+600 {
		t.Fatalf("large messages len=%d truncated=%v bytes=%d", len(largeItems), large["truncated"], len(text))
	}

	fake.resolveErr = &client.AmbiguousPersonError{Query: "Rui", Candidates: []client.Person{{Name: "Rui One", Email: "one@example.com", MRI: "8:orgid:1"}, {Name: "Rui Two", Email: "two@example.com", MRI: "8:orgid:2"}}}
	text, isError = harness.call(t, "messages", map[string]any{"conversation": "conv1", "from": "Rui"})
	if !isError || !strings.Contains(text, "more than one person") || !strings.Contains(text, "one@example.com") {
		t.Fatalf("ambiguous from = %v %s", isError, text)
	}
	fake.resolveErr = nil
	fake.messageErr = &client.AuthError{Reason: "expired"}
	text, isError = harness.call(t, "messages", map[string]any{"conversation": "conv1"})
	if !isError || !strings.Contains(text, "run tms login on the machine that holds the sign-in") {
		t.Fatalf("auth error = %v %s", isError, text)
	}
}

func TestCalendarDefaultsCapsAndBody(t *testing.T) {
	fake := &fakeBackend{calendarEvents: []client.CalendarEvent{{
		Subject:   "Standup",
		Start:     client.TimePoint{DateTime: "2026-07-01T09:00:00.0000000", TimeZone: "Europe/Lisbon"},
		End:       client.TimePoint{DateTime: "2026-07-01T09:30:00.0000000", TimeZone: "Europe/Lisbon"},
		Organizer: client.Organizer{Name: "Ana"},
		Location:  "Room 1",
		JoinURL:   "https://teams.example/join",
		Response:  "accepted",
		Body:      "Agenda",
	}}}
	harness := newTestServer(t, fake)
	text, isError := harness.call(t, "calendar", map[string]any{})
	if isError {
		t.Fatalf("calendar error: %s", text)
	}
	output := decode[map[string]any](t, text)
	events, _ := output["events"].([]any)
	if len(events) != 1 {
		t.Fatalf("events = %s", text)
	}
	options := fake.calendarOptions[len(fake.calendarOptions)-1]
	if options.Limit != 50 || options.IncludeBody || options.From.Day() != 23 || options.Until.Sub(options.From) != 24*time.Hour {
		t.Fatalf("calendar options = %+v", options)
	}
	event := events[0].(map[string]any)
	if event["subject"] != "Standup" || event["organizer"] != "Ana" || event["response"] != "accepted" {
		t.Fatalf("event = %+v", event)
	}
	if _, exists := event["body"]; exists {
		t.Fatalf("body should be omitted: %+v", event)
	}
	if _, exists := event["joinUrl"]; exists {
		t.Fatalf("join link should be omitted: %+v", event)
	}

	text, isError = harness.call(t, "calendar", map[string]any{
		"from":         "2026-07-01",
		"days":         "2",
		"timezone":     "Europe/Lisbon",
		"include_body": true,
		"include_link": true,
	})
	if isError {
		t.Fatalf("calendar explicit error: %s", text)
	}
	output = decode[map[string]any](t, text)
	events, _ = output["events"].([]any)
	event = events[0].(map[string]any)
	if event["start"] != "2026-07-01T09:00:00+01:00" || event["end"] != "2026-07-01T09:30:00+01:00" || event["body"] != "Agenda" || event["joinUrl"] != "https://teams.example/join" {
		t.Fatalf("explicit event = %+v", event)
	}
	options = fake.calendarOptions[len(fake.calendarOptions)-1]
	if !options.IncludeBody || options.Until.Sub(options.From) != 48*time.Hour {
		t.Fatalf("explicit options = %+v", options)
	}

	for _, test := range []struct {
		arguments map[string]any
		want      string
	}{
		{map[string]any{"from": "next week"}, "today, tomorrow, yesterday or YYYY-MM-DD"},
		{map[string]any{"days": 15}, "between 1 and 14"},
		{map[string]any{"timezone": "Mars/Olympus"}, "IANA time zone"},
	} {
		text, isError = harness.call(t, "calendar", test.arguments)
		if !isError || !strings.Contains(text, test.want) {
			t.Fatalf("calendar %+v = %v %s", test.arguments, isError, text)
		}
	}

	fifty := make([]client.CalendarEvent, 50)
	for index := range fifty {
		fifty[index] = client.CalendarEvent{Subject: "Event", Start: client.TimePoint{DateTime: "2026-07-01T09:00:00"}, End: client.TimePoint{DateTime: "2026-07-01T10:00:00"}}
	}
	fake.calendarEvents = fifty
	text, isError = harness.call(t, "calendar", map[string]any{"from": "2026-07-01", "timezone": "Europe/Lisbon"})
	if isError {
		t.Fatalf("fifty events error: %s", text)
	}
	output = decode[map[string]any](t, text)
	if output["truncated"] != true || !strings.Contains(output["hint"].(string), "narrow") {
		t.Fatalf("fifty output = %s", text)
	}
}

func TestSyncCachedReadsAndCacheStatus(t *testing.T) {
	fake := &fakeBackend{
		conversations: []client.Conversation{{ID: "conv1", Kind: client.ConversationKindChat, Topic: "Team chat"}},
		messageResult: client.MessageResult{Messages: []client.Message{
			{ID: "m1", Sender: "8:orgid:a", SenderName: "Ana", Text: "cached hello", Time: "2026-01-01T10:00:00Z"},
		}},
	}
	harness := newTestServer(t, fake)
	text, isError := harness.call(t, "chats", map[string]any{"cached": true})
	if !isError || !strings.Contains(text, "run tms sync") {
		t.Fatalf("missing cache = %v %s", isError, text)
	}
	text, isError = harness.call(t, "cache_status", nil)
	if !isError || !strings.Contains(text, "run tms sync") {
		t.Fatalf("missing cache status = %v %s", isError, text)
	}

	text, isError = harness.call(t, "sync", map[string]any{})
	if isError {
		t.Fatalf("sync error: %s", text)
	}
	report := decode[map[string]any](t, text)
	if report["conversations"] != float64(1) || report["messages"] != float64(1) || report["people"] != float64(1) {
		t.Fatalf("sync report = %s", text)
	}
	if fake.conversationLimit != 25 || fake.messageQueries[0].Limit != 50 {
		t.Fatalf("sync defaults conversation=%d query=%+v", fake.conversationLimit, fake.messageQueries)
	}
	queryCalls := len(fake.messageQueries)
	text, isError = harness.call(t, "chats", map[string]any{"cached": true})
	if isError || !strings.Contains(text, "Team chat") {
		t.Fatalf("cached chats = %v %s", isError, text)
	}
	text, isError = harness.call(t, "messages", map[string]any{"conversation": "conv1", "cached": true})
	if isError || !strings.Contains(text, "cached hello") || len(fake.messageQueries) != queryCalls {
		t.Fatalf("cached messages = %v %s calls=%d", isError, text, len(fake.messageQueries))
	}
	text, isError = harness.call(t, "cache_status", nil)
	if isError {
		t.Fatalf("cache status error: %s", text)
	}
	status := decode[app.CacheStatus](t, text)
	if status.Path != harness.path || status.Conversations != 1 || status.Messages != 1 || status.People != 1 {
		t.Fatalf("cache status = %+v path=%s", status, harness.path)
	}

	fake.messageQueries = nil
	text, isError = harness.call(t, "sync", map[string]any{"limit": "2", "messages": "3"})
	if isError {
		t.Fatalf("sync numeric error: %s", text)
	}
	if fake.conversationLimit != 2 || fake.messageQueries[0].Limit != 3 {
		t.Fatalf("sync numeric conversation=%d query=%+v", fake.conversationLimit, fake.messageQueries)
	}
	link := "https://teams.microsoft.com/l/message/19%3Aabc%40thread.tacv2/123"
	_, isError = harness.call(t, "sync", map[string]any{"conversation": link})
	if isError || fake.queryConversations[len(fake.queryConversations)-1] != "19:abc@thread.tacv2" {
		t.Fatalf("sync link conversation=%s isError=%v", fake.queryConversations[len(fake.queryConversations)-1], isError)
	}
	fake.messageErrors = map[string]error{"conv1": &client.APIError{Status: 500}}
	text, isError = harness.call(t, "sync", map[string]any{})
	if isError {
		t.Fatalf("partial sync should return report: %s", text)
	}
	partial := decode[map[string]any](t, text)
	partialErrors, _ := partial["errors"].([]any)
	if len(partialErrors) != 1 || partialErrors[0].(map[string]any)["conversationId"] != "conv1" {
		t.Fatalf("partial sync = %s", text)
	}
}

func TestCalendarUsesRealClockWhenConfigNowIsNil(t *testing.T) {
	fake := &fakeBackend{calendarEvents: []client.CalendarEvent{{Subject: "Now", Start: client.TimePoint{DateTime: "2026-12-23T09:00:00"}, End: client.TimePoint{DateTime: "2026-12-23T10:00:00"}}}}
	path := filepath.Join(t.TempDir(), "cache", "cache.db")
	cfg := client.DefaultConfig()
	cfg.DataDir = filepath.Dir(path)
	cfg.TimeZone = "Europe/Lisbon"
	cfg.Now = nil
	server := servermcp.NewServer(servermcp.Options{
		Version:       "test",
		Config:        func() client.Config { return cfg },
		Client:        func(client.Config) servermcp.Backend { return fake },
		OpenStore:     func(client.Config) (app.Store, error) { return sqlite.Open(path) },
		OpenReadStore: func(client.Config) (app.Store, error) { return sqlite.OpenReadOnly(path) },
		SafeError:     servermcp.SafeError,
	})
	t.Setenv("TMS_MCP_TEST_TOKEN", "secret-token")
	handler, err := server.HTTPHandler(mcpserver.HTTPOptions{TokenEnv: "TMS_MCP_TEST_TOKEN"})
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	client := sdk.NewClient(&sdk.Implementation{Name: "test-client", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &sdk.StreamableClientTransport{
		Endpoint:             httpServer.URL + "/mcp",
		HTTPClient:           &http.Client{Transport: bearerTransport{token: "secret-token"}},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	result, err := session.CallTool(context.Background(), &sdk.CallToolParams{Name: "calendar", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("calendar error: %+v", result)
	}
	if len(fake.calendarOptions) != 1 {
		t.Fatalf("calendar options = %+v", fake.calendarOptions)
	}
}
