package app

import (
	"context"
	"time"

	"github.com/eduvhc/connectors/teams/client"
)

type Source interface {
	Chats(ctx context.Context, limit int) ([]client.Conversation, error)
	Conversations(ctx context.Context, limit int) ([]client.Conversation, error)
	QueryMessages(ctx context.Context, conversationID string, query client.MessageQuery) (client.MessageResult, error)
	SearchPeople(ctx context.Context, query string) ([]client.Person, error)
	ResolvePerson(ctx context.Context, query string) (client.Person, error)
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

type PruneReport struct {
	Messages      int `json:"messages"`
	Conversations int `json:"conversations"`
	People        int `json:"people"`
}

type Store interface {
	UpsertConversations(ctx context.Context, conversations []client.Conversation) error
	Conversations(ctx context.Context, query ConversationQuery) ([]client.Conversation, error)
	UpsertMessages(ctx context.Context, conversationID string, messages []client.Message) error
	Messages(ctx context.Context, query MessageQuery) ([]client.Message, error)
	UpsertPeople(ctx context.Context, people []client.Person) error
	People(ctx context.Context, query string) ([]client.Person, error)
	SyncState(ctx context.Context, conversationID string) (SyncState, error)
	SaveSyncState(ctx context.Context, state SyncState) error
	Status(ctx context.Context) (CacheStatus, error)
	Clear(ctx context.Context, conversationID string) error
	Prune(ctx context.Context, before time.Time) (PruneReport, error)
	Close() error
}
