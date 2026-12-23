package mcp

import (
	"context"
	"errors"
	"strings"

	"github.com/eduvhc/connectors/kit/mcpserver"
	"github.com/eduvhc/connectors/teams/internal/app"
)

type syncInput struct {
	Conversation string `json:"conversation,omitempty" jsonschema:"conversation id or Teams link to sync one conversation"`
	Limit        int    `json:"limit,omitempty" jsonschema:"number of conversations, default 25, at most 50"`
	Messages     int    `json:"messages,omitempty" jsonschema:"messages per conversation, default 50, at most 100"`
}

type syncFailure struct {
	ConversationID string `json:"conversationId"`
	Error          string `json:"error"`
}

type syncOutput struct {
	Conversations int           `json:"conversations"`
	Messages      int           `json:"messages"`
	People        int           `json:"people"`
	Warnings      []string      `json:"warnings,omitempty"`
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
	retention, err := app.RetentionFromEnv()
	if err != nil {
		return syncOutput{}, mcpserver.Faultf("%v", err)
	}
	limit := mcpserver.Limit(input.Limit, app.DefaultSyncConversations, maxSyncConversation)
	messageLimit := mcpserver.Limit(input.Messages, app.DefaultSyncMessages, maxSyncMessages)
	parent := ctx
	ctx, cancel := context.WithTimeout(ctx, t.options.SyncBudget)
	defer cancel()
	service := app.NewService(t.backend(cfg), store)
	report, err := service.Sync(ctx, app.SyncOptions{
		ConversationID:          app.ResolveConversationArgument(strings.TrimSpace(input.Conversation)),
		ConversationLimit:       limit,
		MessagesPerConversation: messageLimit,
		Retention:               retention,
	})
	output := syncOutput{Conversations: report.Conversations, Messages: report.Messages, People: report.People, Warnings: report.Warnings}
	if budgetSpent := parent.Err() == nil && errors.Is(ctx.Err(), context.DeadlineExceeded); budgetSpent {
		output.Warnings = append(output.Warnings, "stopped at the sync time budget; run sync again to continue")
	} else if err != nil {
		return syncOutput{}, err
	}
	for _, failure := range report.Errors {
		output.Errors = append(output.Errors, syncFailure{
			ConversationID: failure.ConversationID,
			Error:          failure.Error,
		})
	}
	return output, nil
}
