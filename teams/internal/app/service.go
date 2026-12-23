package app

import (
	"context"
	"errors"
	"strings"
	"time"

	teams "github.com/eduvhc/tms/teams"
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

func (s *Service) Chats(ctx context.Context, limit int, options ReadOptions) ([]teams.Conversation, error) {
	if options.Cached {
		return s.store.Conversations(ctx, ConversationQuery{Kind: teams.ConversationKindChat, Limit: limit})
	}
	return s.source.Chats(ctx, limit)
}

func (s *Service) Messages(ctx context.Context, conversationID string, query teams.MessageQuery, options ReadOptions) (teams.MessageResult, error) {
	if options.Cached {
		messages, err := s.store.Messages(ctx, MessageQuery{
			ConversationID: conversationID,
			ThreadRoot:     query.ThreadRoot,
			FromMRI:        query.FromMRI,
			Limit:          query.Limit,
		})
		if err != nil {
			return teams.MessageResult{}, err
		}
		return teams.MessageResult{Messages: messages}, nil
	}
	return s.source.QueryMessages(ctx, conversationID, query)
}

func (s *Service) People(ctx context.Context, query string, options ReadOptions) ([]teams.Person, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, errors.New("people query is required")
	}
	if options.Cached {
		return s.store.People(ctx, query)
	}
	return s.source.SearchPeople(ctx, query)
}

func (s *Service) ResolvePerson(ctx context.Context, query string, options ReadOptions) (teams.Person, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return teams.Person{}, errors.New("people query is required")
	}
	if options.Cached {
		if strings.HasPrefix(query, "8:") {
			return teams.Person{MRI: query}, nil
		}
		candidates, err := s.store.People(ctx, query)
		if err != nil {
			return teams.Person{}, err
		}
		return teams.MatchPerson(query, candidates)
	}
	return s.source.ResolvePerson(ctx, query)
}

func (s *Service) Status(ctx context.Context) (CacheStatus, error) {
	return s.store.Status(ctx)
}

func (s *Service) Clear(ctx context.Context, conversationID string) error {
	return s.store.Clear(ctx, conversationID)
}
