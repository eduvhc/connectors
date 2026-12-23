package cli

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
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
	clearErr              error
	statusErr             error
	pruneBefore           time.Time
	pruneReport           app.PruneReport
	pruneErr              error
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
	return s.status, s.statusErr
}

func (s *cliStore) Clear(_ context.Context, conversationID string) error {
	s.clearCalls++
	s.clearConversation = conversationID
	return s.clearErr
}

func (s *cliStore) Prune(_ context.Context, before time.Time) (app.PruneReport, error) {
	s.pruneBefore = before
	return s.pruneReport, s.pruneErr
}

func (s *cliStore) Close() error {
	s.closeCalls++
	return nil
}
