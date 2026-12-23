package app

import (
	"context"

	"github.com/eduvhc/connectors/teams/client"
)

type fakeSource struct {
	chats              []client.Conversation
	chatsErr           error
	conversations      []client.Conversation
	conversationsErr   error
	messages           map[string]client.MessageResult
	messageErrors      map[string]error
	people             []client.Person
	person             client.Person
	resolveErr         error
	chatLimit          int
	conversationLimit  int
	chatCalls          int
	conversationCalls  int
	queryConversations []string
	queryCalls         []client.MessageQuery
	peopleCalls        int
	lastPeopleQuery    string
	resolveCalls       int
	lastResolveQuery   string
}

func (s *fakeSource) Chats(_ context.Context, limit int) ([]client.Conversation, error) {
	s.chatCalls++
	s.chatLimit = limit
	return s.chats, s.chatsErr
}

func (s *fakeSource) Conversations(_ context.Context, limit int) ([]client.Conversation, error) {
	s.conversationCalls++
	s.conversationLimit = limit
	return s.conversations, s.conversationsErr
}

func (s *fakeSource) QueryMessages(_ context.Context, conversationID string, query client.MessageQuery) (client.MessageResult, error) {
	s.queryConversations = append(s.queryConversations, conversationID)
	s.queryCalls = append(s.queryCalls, query)
	if err := s.messageErrors[conversationID]; err != nil {
		return client.MessageResult{}, err
	}
	if result, ok := s.messages[conversationID]; ok {
		return result, nil
	}
	return client.MessageResult{}, nil
}

func (s *fakeSource) SearchPeople(_ context.Context, query string) ([]client.Person, error) {
	s.peopleCalls++
	s.lastPeopleQuery = query
	return s.people, nil
}

func (s *fakeSource) ResolvePerson(_ context.Context, query string) (client.Person, error) {
	s.resolveCalls++
	s.lastResolveQuery = query
	if s.resolveErr != nil {
		return client.Person{}, s.resolveErr
	}
	return s.person, nil
}
