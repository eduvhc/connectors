package mcp_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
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
	blockMessages      bool
	syncBudget         time.Duration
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

func (f *fakeBackend) QueryMessages(ctx context.Context, conversationID string, query client.MessageQuery) (client.MessageResult, error) {
	f.queryConversations = append(f.queryConversations, conversationID)
	f.messageQueries = append(f.messageQueries, query)
	if f.blockMessages {
		<-ctx.Done()
		return client.MessageResult{}, ctx.Err()
	}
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
		SyncBudget:    fake.syncBudget,
	})
	t.Setenv(app.RetentionEnv, "0")
	t.Setenv("TMS_MCP_TEST_TOKEN", "secret-token-for-tests")
	handler, err := server.HTTPHandler(mcpserver.HTTPOptions{TokenEnv: "TMS_MCP_TEST_TOKEN"})
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(handler)
	t.Cleanup(httpServer.Close)
	client := sdk.NewClient(&sdk.Implementation{Name: "test-client", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &sdk.StreamableClientTransport{
		Endpoint:             httpServer.URL + "/mcp",
		HTTPClient:           &http.Client{Transport: bearerTransport{token: "secret-token-for-tests"}},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return &testServer{server: server, sdk: session, fake: fake, path: path, cfg: cfg}
}
