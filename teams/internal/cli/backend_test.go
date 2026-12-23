package cli

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	teams "github.com/eduvhc/tms/teams"
)

type fakeBackend struct {
	people             []teams.Person
	ambiguous          bool
	result             teams.MessageResult
	results            map[string]teams.MessageResult
	messageErrors      map[string]error
	conversations      []teams.Conversation
	chats              []teams.Conversation
	lastQuery          teams.MessageQuery
	lastConversationID string
	chatCalls          int
	queryCalls         int
	conversationCalls  int
	peopleCalls        int
	resolveCalls       int
}

func (f *fakeBackend) Login(context.Context, io.Writer) error      { return nil }
func (f *fakeBackend) AuthStatus(context.Context) teams.AuthStatus { return teams.AuthStatus{} }
func (f *fakeBackend) Chats(context.Context, int) ([]teams.Conversation, error) {
	f.chatCalls++
	return f.chats, nil
}
func (f *fakeBackend) Conversations(context.Context, int) ([]teams.Conversation, error) {
	f.conversationCalls++
	return f.conversations, nil
}
func (f *fakeBackend) Channels(context.Context) ([]teams.Channel, error) { return nil, nil }
func (f *fakeBackend) Messages(context.Context, string, teams.MessageOptions) ([]teams.Message, error) {
	return nil, nil
}
func (f *fakeBackend) QueryMessages(_ context.Context, conversationID string, query teams.MessageQuery) (teams.MessageResult, error) {
	f.queryCalls++
	f.lastQuery = query
	f.lastConversationID = conversationID
	if err := f.messageErrors[conversationID]; err != nil {
		return teams.MessageResult{}, err
	}
	if result, ok := f.results[conversationID]; ok {
		return result, nil
	}
	return f.result, nil
}
func (f *fakeBackend) Calendar(context.Context, teams.CalendarOptions) ([]teams.CalendarEvent, error) {
	return nil, nil
}
func (f *fakeBackend) Presence(context.Context) (*teams.PresenceStatus, error) { return nil, nil }
func (f *fakeBackend) SearchPeople(context.Context, string) ([]teams.Person, error) {
	f.peopleCalls++
	return f.people, nil
}
func (f *fakeBackend) ResolvePerson(_ context.Context, query string) (teams.Person, error) {
	f.resolveCalls++
	if f.ambiguous {
		return teams.Person{}, &teams.AmbiguousPersonError{Query: query, Candidates: f.people}
	}
	if len(f.people) == 0 {
		return teams.Person{}, teams.ErrPersonNotFound
	}
	return f.people[0], nil
}

func TestPeopleFindAndAmbiguousFilter(t *testing.T) {
	backend := &fakeBackend{people: []teams.Person{
		{MRI: "8:orgid:1", Name: "Rui Gaspar", Email: "rui.gaspar@example.com", JobTitle: "Engineer"},
		{MRI: "8:orgid:2", Name: "Rui Silva", Email: "rui.silva@example.com"},
	}}
	var out, errBuf bytes.Buffer
	app := NewApp("test", &out, &errBuf)
	app.client = func(teams.Config) Backend { return backend }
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
	backend.result = teams.MessageResult{Messages: []teams.Message{{ID: "m1", Sender: "8:orgid:1", SenderName: "Rui Gaspar", Text: "hello"}}}
	if code := app.Run(context.Background(), []string{"messages", "19:abc@thread.tacv2", "--from", "Rui", "-n", "2", "--json"}); code != 0 {
		t.Fatalf("filtered messages failed: %d %s", code, errBuf.String())
	}
	if backend.lastQuery.FromMRI != "8:orgid:1" || backend.lastQuery.Limit != 2 || !strings.Contains(out.String(), "m1") {
		t.Fatalf("unexpected query/output: %+v %s", backend.lastQuery, out.String())
	}
}
