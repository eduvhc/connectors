package app

import (
	"context"
	"slices"
	"strings"

	teams "github.com/eduvhc/tms/teams"
)

type fakeSource struct {
	chats              []teams.Conversation
	chatsErr           error
	conversations      []teams.Conversation
	conversationsErr   error
	messages           map[string]teams.MessageResult
	messageErrors      map[string]error
	people             []teams.Person
	person             teams.Person
	resolveErr         error
	chatLimit          int
	conversationLimit  int
	chatCalls          int
	conversationCalls  int
	queryConversations []string
	queryCalls         []teams.MessageQuery
	peopleCalls        int
	lastPeopleQuery    string
	resolveCalls       int
	lastResolveQuery   string
}

func (s *fakeSource) Chats(_ context.Context, limit int) ([]teams.Conversation, error) {
	s.chatCalls++
	s.chatLimit = limit
	return s.chats, s.chatsErr
}

func (s *fakeSource) Conversations(_ context.Context, limit int) ([]teams.Conversation, error) {
	s.conversationCalls++
	s.conversationLimit = limit
	return s.conversations, s.conversationsErr
}

func (s *fakeSource) QueryMessages(_ context.Context, conversationID string, query teams.MessageQuery) (teams.MessageResult, error) {
	s.queryConversations = append(s.queryConversations, conversationID)
	s.queryCalls = append(s.queryCalls, query)
	if err := s.messageErrors[conversationID]; err != nil {
		return teams.MessageResult{}, err
	}
	if result, ok := s.messages[conversationID]; ok {
		return result, nil
	}
	return teams.MessageResult{}, nil
}

func (s *fakeSource) SearchPeople(_ context.Context, query string) ([]teams.Person, error) {
	s.peopleCalls++
	s.lastPeopleQuery = query
	return s.people, nil
}

func (s *fakeSource) ResolvePerson(_ context.Context, query string) (teams.Person, error) {
	s.resolveCalls++
	s.lastResolveQuery = query
	if s.resolveErr != nil {
		return teams.Person{}, s.resolveErr
	}
	return s.person, nil
}

type fakeStore struct {
	conversations      map[string]teams.Conversation
	messages           map[string]teams.Message
	people             map[string]teams.Person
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
}

var _ Store = (*fakeStore)(nil)

func newFakeStore() *fakeStore {
	return &fakeStore{
		conversations: map[string]teams.Conversation{},
		messages:      map[string]teams.Message{},
		people:        map[string]teams.Person{},
		syncStates:    map[string]SyncState{},
	}
}

func (s *fakeStore) ensure() {
	if s.conversations == nil {
		s.conversations = map[string]teams.Conversation{}
	}
	if s.messages == nil {
		s.messages = map[string]teams.Message{}
	}
	if s.people == nil {
		s.people = map[string]teams.Person{}
	}
	if s.syncStates == nil {
		s.syncStates = map[string]SyncState{}
	}
}

func (s *fakeStore) UpsertConversations(_ context.Context, conversations []teams.Conversation) error {
	s.ensure()
	for _, conversation := range conversations {
		s.conversations[conversation.ID] = conversation
	}
	return nil
}

func (s *fakeStore) Conversations(_ context.Context, query ConversationQuery) ([]teams.Conversation, error) {
	s.conversationCalls++
	s.conversationQuery = query
	s.ensure()
	items := make([]teams.Conversation, 0, len(s.conversations))
	for _, conversation := range s.conversations {
		if query.Kind != "" && conversation.Kind != query.Kind {
			continue
		}
		items = append(items, conversation)
	}
	slices.SortFunc(items, func(a, b teams.Conversation) int {
		left, right := "", ""
		if a.LastMessage != nil {
			left = a.LastMessage.Time
		}
		if b.LastMessage != nil {
			right = b.LastMessage.Time
		}
		if left != right {
			if left > right {
				return -1
			}
			return 1
		}
		return strings.Compare(a.ID, b.ID)
	})
	if query.Limit > 0 && len(items) > query.Limit {
		items = items[:query.Limit]
	}
	return items, nil
}

func (s *fakeStore) UpsertMessages(_ context.Context, conversationID string, messages []teams.Message) error {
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

func (s *fakeStore) Messages(_ context.Context, query MessageQuery) ([]teams.Message, error) {
	s.messageCalls++
	s.messageQuery = query
	s.ensure()
	items := make([]teams.Message, 0, len(s.messages))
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
		items = append(items, message)
	}
	slices.SortFunc(items, func(a, b teams.Message) int {
		if a.Time != b.Time {
			return strings.Compare(a.Time, b.Time)
		}
		return strings.Compare(a.ID, b.ID)
	})
	if query.Limit > 0 && len(items) > query.Limit {
		items = items[len(items)-query.Limit:]
	}
	return items, nil
}

func (s *fakeStore) UpsertPeople(_ context.Context, people []teams.Person) error {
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

func (s *fakeStore) People(_ context.Context, query string) ([]teams.Person, error) {
	s.peopleCalls++
	s.lastPeopleQuery = query
	s.ensure()
	lowered := strings.ToLower(query)
	items := make([]teams.Person, 0)
	for _, person := range s.people {
		match := false
		switch {
		case strings.HasPrefix(query, "8:"):
			match = person.MRI == query
		default:
			match = strings.HasPrefix(strings.ToLower(person.Name), lowered) || strings.EqualFold(person.Email, query)
		}
		if match {
			items = append(items, person)
		}
	}
	slices.SortFunc(items, func(a, b teams.Person) int {
		left := strings.ToLower(a.Name + "\x00" + a.Email)
		right := strings.ToLower(b.Name + "\x00" + b.Email)
		if left != right {
			return strings.Compare(left, right)
		}
		return strings.Compare(a.MRI, b.MRI)
	})
	return items, nil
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
		s.conversations = map[string]teams.Conversation{}
		s.messages = map[string]teams.Message{}
		s.people = map[string]teams.Person{}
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
