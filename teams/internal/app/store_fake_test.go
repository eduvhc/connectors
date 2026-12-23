package app

import (
	"context"
	"time"

	"github.com/eduvhc/connectors/teams/client"
)

type fakeStore struct {
	conversations      map[string]client.Conversation
	messages           map[string]client.Message
	people             map[string]client.Person
	syncStates         map[string]SyncState
	conversationQuery  ConversationQuery
	conversationCalls  int
	messageQuery       MessageQuery
	messageCalls       int
	lastPeopleQuery    string
	peopleCalls        int
	clearConversation  string
	clearCalls         int
	status             CacheStatus
	statusCalls        int
	closed             bool
	upsertPeopleCount  int
	upsertMessageCount int
	pruneBefore        time.Time
	pruneCalls         int
	pruneReport        PruneReport
	pruneErr           error
}

var _ Store = (*fakeStore)(nil)

func newFakeStore() *fakeStore {
	return &fakeStore{
		conversations: map[string]client.Conversation{},
		messages:      map[string]client.Message{},
		people:        map[string]client.Person{},
		syncStates:    map[string]SyncState{},
	}
}

func (s *fakeStore) ensure() {
	if s.conversations == nil {
		s.conversations = map[string]client.Conversation{}
	}
	if s.messages == nil {
		s.messages = map[string]client.Message{}
	}
	if s.people == nil {
		s.people = map[string]client.Person{}
	}
	if s.syncStates == nil {
		s.syncStates = map[string]SyncState{}
	}
}

func (s *fakeStore) UpsertConversations(_ context.Context, conversations []client.Conversation) error {
	s.ensure()
	for _, conversation := range conversations {
		s.conversations[conversation.ID] = conversation
	}
	return nil
}

func (s *fakeStore) UpsertMessages(_ context.Context, conversationID string, messages []client.Message) error {
	s.ensure()
	s.upsertMessageCount += len(messages)
	for _, message := range messages {
		if message.ConversationID == "" {
			message.ConversationID = conversationID
		}
		s.messages[message.ID] = message
	}
	return nil
}

func (s *fakeStore) UpsertPeople(_ context.Context, people []client.Person) error {
	s.ensure()
	s.upsertPeopleCount += len(people)
	for _, person := range people {
		existing := s.people[person.MRI]
		if existing.MRI == "" {
			existing.MRI = person.MRI
		}
		if person.Name != "" {
			existing.Name = person.Name
		}
		if person.Email != "" {
			existing.Email = person.Email
		}
		if person.JobTitle != "" {
			existing.JobTitle = person.JobTitle
		}
		if person.Department != "" {
			existing.Department = person.Department
		}
		s.people[person.MRI] = existing
	}
	return nil
}

func (s *fakeStore) SyncState(_ context.Context, conversationID string) (SyncState, error) {
	s.ensure()
	state, ok := s.syncStates[conversationID]
	if !ok {
		return SyncState{ConversationID: conversationID}, nil
	}
	return state, nil
}

func (s *fakeStore) SaveSyncState(_ context.Context, state SyncState) error {
	s.ensure()
	s.syncStates[state.ConversationID] = state
	return nil
}

func (s *fakeStore) Status(context.Context) (CacheStatus, error) {
	s.statusCalls++
	return s.status, nil
}

func (s *fakeStore) Clear(_ context.Context, conversationID string) error {
	s.clearCalls++
	s.clearConversation = conversationID
	s.ensure()
	if conversationID == "" {
		s.conversations = map[string]client.Conversation{}
		s.messages = map[string]client.Message{}
		s.people = map[string]client.Person{}
		s.syncStates = map[string]SyncState{}
		return nil
	}
	delete(s.conversations, conversationID)
	delete(s.syncStates, conversationID)
	for id, message := range s.messages {
		if message.ConversationID == conversationID {
			delete(s.messages, id)
		}
	}
	return nil
}

func (s *fakeStore) Close() error {
	s.closed = true
	return nil
}

func (s *fakeStore) Prune(_ context.Context, before time.Time) (PruneReport, error) {
	s.pruneCalls++
	s.pruneBefore = before
	return s.pruneReport, s.pruneErr
}
