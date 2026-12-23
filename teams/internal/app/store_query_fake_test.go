package app

import (
	"context"
	"slices"
	"strings"

	"github.com/eduvhc/connectors/teams/client"
)

func (s *fakeStore) Conversations(_ context.Context, query ConversationQuery) ([]client.Conversation, error) {
	s.conversationCalls++
	s.conversationQuery = query
	s.ensure()
	items := make([]client.Conversation, 0, len(s.conversations))
	for _, conversation := range s.conversations {
		if query.Kind != "" && conversation.Kind != query.Kind {
			continue
		}
		items = append(items, conversation)
	}
	slices.SortFunc(items, func(a, b client.Conversation) int {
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

func (s *fakeStore) Messages(_ context.Context, query MessageQuery) ([]client.Message, error) {
	s.messageCalls++
	s.messageQuery = query
	s.ensure()
	items := make([]client.Message, 0, len(s.messages))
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
	slices.SortFunc(items, func(a, b client.Message) int {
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

func (s *fakeStore) People(_ context.Context, query string) ([]client.Person, error) {
	s.peopleCalls++
	s.lastPeopleQuery = query
	s.ensure()
	lowered := strings.ToLower(query)
	items := make([]client.Person, 0)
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
	slices.SortFunc(items, func(a, b client.Person) int {
		left := strings.ToLower(a.Name + "\x00" + a.Email)
		right := strings.ToLower(b.Name + "\x00" + b.Email)
		if left != right {
			return strings.Compare(left, right)
		}
		return strings.Compare(a.MRI, b.MRI)
	})
	return items, nil
}
