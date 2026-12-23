package app

import (
	"context"

	teams "github.com/eduvhc/tms/teams"
)

type Source interface {
	Chats(ctx context.Context, limit int) ([]teams.Conversation, error)
	Conversations(ctx context.Context, limit int) ([]teams.Conversation, error)
	QueryMessages(ctx context.Context, conversationID string, query teams.MessageQuery) (teams.MessageResult, error)
	SearchPeople(ctx context.Context, query string) ([]teams.Person, error)
	ResolvePerson(ctx context.Context, query string) (teams.Person, error)
}

type ReadOptions struct {
	Cached bool
}

type ConversationQuery struct {
	Kind  string
	Limit int
}

type MessageQuery struct {
	ConversationID string
	ThreadRoot     string
	FromMRI        string
	Limit          int
}

type SyncState struct {
	ConversationID  string
	NewestMessageID string
	LastSyncAt      string
	LastError       string
}

type CacheStatus struct {
	Path          string `json:"path"`
	Conversations int    `json:"conversations"`
	Messages      int    `json:"messages"`
	People        int    `json:"people"`
}

type Store interface {
	UpsertConversations(ctx context.Context, conversations []teams.Conversation) error
	Conversations(ctx context.Context, query ConversationQuery) ([]teams.Conversation, error)
	UpsertMessages(ctx context.Context, conversationID string, messages []teams.Message) error
	Messages(ctx context.Context, query MessageQuery) ([]teams.Message, error)
	UpsertPeople(ctx context.Context, people []teams.Person) error
	People(ctx context.Context, query string) ([]teams.Person, error)
	SyncState(ctx context.Context, conversationID string) (SyncState, error)
	SaveSyncState(ctx context.Context, state SyncState) error
	Status(ctx context.Context) (CacheStatus, error)
	Clear(ctx context.Context, conversationID string) error
	Close() error
}
