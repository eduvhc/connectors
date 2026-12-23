package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/eduvhc/connectors/teams/client"
)

const (
	DefaultSyncConversations = 25
	DefaultSyncMessages      = 50
)

type Service struct {
	source Source
	store  Store
	now    func() time.Time
}

func NewService(source Source, store Store) *Service {
	return &Service{source: source, store: store, now: time.Now}
}

func (s *Service) Chats(ctx context.Context, limit int, options ReadOptions) ([]client.Conversation, error) {
	if options.Cached {
		return s.store.Conversations(ctx, ConversationQuery{Kind: client.ConversationKindChat, Limit: limit})
	}
	return s.source.Chats(ctx, limit)
}

func (s *Service) Messages(ctx context.Context, conversationID string, query client.MessageQuery, options ReadOptions) (client.MessageResult, error) {
	if options.Cached {
		messages, err := s.store.Messages(ctx, MessageQuery{
			ConversationID: conversationID,
			ThreadRoot:     query.ThreadRoot,
			FromMRI:        query.FromMRI,
			Limit:          query.Limit,
		})
		if err != nil {
			return client.MessageResult{}, err
		}
		return client.MessageResult{Messages: messages}, nil
	}
	return s.source.QueryMessages(ctx, conversationID, query)
}

func (s *Service) People(ctx context.Context, query string, options ReadOptions) ([]client.Person, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, errors.New("people query is required")
	}
	if options.Cached {
		return s.store.People(ctx, query)
	}
	return s.source.SearchPeople(ctx, query)
}

func (s *Service) ResolvePerson(ctx context.Context, query string, options ReadOptions) (client.Person, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return client.Person{}, errors.New("people query is required")
	}
	if options.Cached {
		if strings.HasPrefix(query, "8:") {
			return client.Person{MRI: query}, nil
		}
		candidates, err := s.store.People(ctx, query)
		if err != nil {
			return client.Person{}, err
		}
		return client.MatchPerson(query, candidates)
	}
	return s.source.ResolvePerson(ctx, query)
}

func (s *Service) Status(ctx context.Context) (CacheStatus, error) {
	return s.store.Status(ctx)
}

func (s *Service) Clear(ctx context.Context, conversationID string) error {
	return s.store.Clear(ctx, conversationID)
}
