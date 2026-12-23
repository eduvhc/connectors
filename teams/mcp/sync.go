package mcp

import (
	"context"
	"strings"

	"github.com/eduvhc/connectors/kit/mcpserver"
	"github.com/eduvhc/connectors/teams/internal/app"
)

type syncInput struct {
	Conversation string `json:"conversation,omitempty" jsonschema:"conversation id or Teams link to sync one conversation"`
	Limit        int    `json:"limit,omitempty" jsonschema:"number of conversations, default 25"`
	Messages     int    `json:"messages,omitempty" jsonschema:"messages per conversation, default 50"`
}

type syncFailure struct {
	ConversationID string `json:"conversationId"`
	Error          string `json:"error"`
}

type syncOutput struct {
	Conversations int           `json:"conversations"`
	Messages      int           `json:"messages"`
	People        int           `json:"people"`
	Errors        []syncFailure `json:"errors,omitempty"`
}

func (t *toolset) sync(ctx context.Context, input syncInput) (syncOutput, error) {
	cfg := t.config()
	if t.options.OpenStore == nil {
		return syncOutput{}, mcpserver.Faultf("local cache is not configured")
	}
	store, err := t.options.OpenStore(cfg)
	if err != nil {
		return syncOutput{}, err
	}
	defer store.Close()
	limit := input.Limit
	if limit <= 0 {
		limit = app.DefaultSyncConversations
	}
	messageLimit := input.Messages
	if messageLimit <= 0 {
		messageLimit = app.DefaultSyncMessages
	}
	service := app.NewService(t.backend(cfg), store)
	report, err := service.Sync(ctx, app.SyncOptions{
		ConversationID:          app.ResolveConversationArgument(strings.TrimSpace(input.Conversation)),
		ConversationLimit:       limit,
		MessagesPerConversation: messageLimit,
	})
	if err != nil {
		return syncOutput{}, err
	}
	output := syncOutput{Conversations: report.Conversations, Messages: report.Messages, People: report.People}
	for _, failure := range report.Errors {
		output.Errors = append(output.Errors, syncFailure{
			ConversationID: failure.ConversationID,
			Error:          failure.Error,
		})
	}
	return output, nil
}
