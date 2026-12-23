package cli

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/eduvhc/connectors/teams/client"
)

type fakeBackend struct {
	people             []client.Person
	ambiguous          bool
	result             client.MessageResult
	results            map[string]client.MessageResult
	messageErrors      map[string]error
	conversations      []client.Conversation
	chats              []client.Conversation
	lastQuery          client.MessageQuery
	lastConversationID string
	chatCalls          int
	queryCalls         int
	conversationCalls  int
	peopleCalls        int
	resolveCalls       int
	loginErr           error
	loginText          string
	auth               client.AuthStatus
	channels           []client.Channel
	events             []client.CalendarEvent
	presence           *client.PresenceStatus
	readErr            error
}

func (f *fakeBackend) Login(_ context.Context, output io.Writer) error {
	io.WriteString(output, f.loginText)
	return f.loginErr
}
func (f *fakeBackend) AuthStatus(context.Context) client.AuthStatus { return f.auth }
func (f *fakeBackend) Chats(context.Context, int) ([]client.Conversation, error) {
	f.chatCalls++
	return f.chats, f.readErr
}
func (f *fakeBackend) Conversations(context.Context, int) ([]client.Conversation, error) {
	f.conversationCalls++
	return f.conversations, nil
}
func (f *fakeBackend) Channels(context.Context) ([]client.Channel, error) {
	return f.channels, f.readErr
}
func (f *fakeBackend) Messages(context.Context, string, client.MessageOptions) ([]client.Message, error) {
	return nil, nil
}
func (f *fakeBackend) QueryMessages(_ context.Context, conversationID string, query client.MessageQuery) (client.MessageResult, error) {
	f.queryCalls++
	f.lastQuery = query
	f.lastConversationID = conversationID
	if err := f.messageErrors[conversationID]; err != nil {
		return client.MessageResult{}, err
	}
	if result, ok := f.results[conversationID]; ok {
		return result, nil
	}
	return f.result, nil
}
func (f *fakeBackend) Calendar(context.Context, client.CalendarOptions) ([]client.CalendarEvent, error) {
	return f.events, f.readErr
}
func (f *fakeBackend) Presence(context.Context) (*client.PresenceStatus, error) {
	return f.presence, f.readErr
}
func (f *fakeBackend) SearchPeople(context.Context, string) ([]client.Person, error) {
	f.peopleCalls++
	return f.people, nil
}
func (f *fakeBackend) ResolvePerson(_ context.Context, query string) (client.Person, error) {
	f.resolveCalls++
	if f.ambiguous {
		return client.Person{}, &client.AmbiguousPersonError{Query: query, Candidates: f.people}
	}
	if len(f.people) == 0 {
		return client.Person{}, client.ErrPersonNotFound
	}
	return f.people[0], nil
}

func TestPeopleFindAndAmbiguousFilter(t *testing.T) {
	backend := &fakeBackend{people: []client.Person{
		{MRI: "8:orgid:1", Name: "Rui Gaspar", Email: "rui.gaspar@example.com", JobTitle: "Engineer"},
		{MRI: "8:orgid:2", Name: "Rui Silva", Email: "rui.silva@example.com"},
	}}
	var out, errBuf bytes.Buffer
	app := NewApp("test", &out, &errBuf)
	app.client = func(client.Config) Backend { return backend }
	if code := app.Run(context.Background(), []string{"people", "find", "Rui", "--json"}); code != 0 {
		t.Fatalf("people find failed: %d %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "8:orgid:1") || !strings.Contains(out.String(), "rui.gaspar@example.com") {
		t.Fatalf("missing candidate output: %s", out.String())
	}
	out.Reset()
	errBuf.Reset()
	backend.ambiguous = true
	if code := app.Run(context.Background(), []string{"messages", "19:abc@thread.tacv2", "--from", "Rui"}); code != 1 {
		t.Fatalf("ambiguous filter should fail: %d", code)
	}
	if !strings.Contains(errBuf.String(), "More than one person matches") || !strings.Contains(errBuf.String(), "Use an email or MRI") {
		t.Fatalf("missing ambiguity guidance: %s", errBuf.String())
	}
	out.Reset()
	errBuf.Reset()
	backend.ambiguous = false
	backend.result = client.MessageResult{Messages: []client.Message{{ID: "m1", Sender: "8:orgid:1", SenderName: "Rui Gaspar", Text: "hello"}}}
	if code := app.Run(context.Background(), []string{"messages", "19:abc@thread.tacv2", "--from", "Rui", "-n", "2", "--json"}); code != 0 {
		t.Fatalf("filtered messages failed: %d %s", code, errBuf.String())
	}
	if backend.lastQuery.FromMRI != "8:orgid:1" || backend.lastQuery.Limit != 2 || !strings.Contains(out.String(), "m1") {
		t.Fatalf("unexpected query/output: %+v %s", backend.lastQuery, out.String())
	}
}
