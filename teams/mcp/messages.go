package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/eduvhc/connectors/kit/text"

	"github.com/eduvhc/connectors/kit/mcpserver"
	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
)

type messagesInput struct {
	Conversation string `json:"conversation" jsonschema:"conversation id or Teams link"`
	Limit        int    `json:"limit,omitempty" jsonschema:"number of messages, 1 to 50"`
	From         string `json:"from,omitempty" jsonschema:"sender name, email or MRI"`
	Thread       string `json:"thread,omitempty" jsonschema:"root message id for a channel thread"`
	Cached       bool   `json:"cached,omitempty" jsonschema:"read from the local cache only"`
}

type messageItem struct {
	ID         string `json:"id"`
	Time       string `json:"time,omitempty"`
	SenderName string `json:"senderName,omitempty"`
	Text       string `json:"text"`
	ReplyCount int    `json:"replyCount,omitempty"`
}

type messagesOutput struct {
	Messages  []messageItem `json:"messages"`
	Truncated bool          `json:"truncated,omitempty"`
	Hint      string        `json:"hint,omitempty"`
}

func (t *toolset) messages(ctx context.Context, input messagesInput) (messagesOutput, error) {
	conversation := app.ResolveConversationArgument(strings.TrimSpace(input.Conversation))
	if conversation == "" {
		return messagesOutput{}, mcpserver.Faultf("conversation is required; pass a conversation id or Teams link")
	}
	cfg := t.config()
	service, closeFn, err := t.readService(cfg, input.Cached)
	if err != nil {
		return messagesOutput{}, cacheError(err)
	}
	defer closeFn()
	readOptions := app.ReadOptions{Cached: input.Cached}
	query := client.MessageQuery{
		Limit:      mcpserver.Limit(input.Limit, 20, 50),
		ThreadRoot: strings.TrimSpace(input.Thread),
		ScanLimit:  client.DefaultMessageScanLimit,
	}
	if from := strings.TrimSpace(input.From); from != "" {
		person, resolveErr := service.ResolvePerson(ctx, from, readOptions)
		if resolveErr != nil {
			var ambiguous *client.AmbiguousPersonError
			if errors.As(resolveErr, &ambiguous) {
				return messagesOutput{}, mcpserver.Faultf("from %q matches more than one person; retry with an email or MRI: %s", input.From, candidateSummary(ambiguous.Candidates))
			}
			return messagesOutput{}, fmt.Errorf("from: %w", resolveErr)
		}
		query.FromMRI = person.MRI
	}
	result, err := service.Messages(ctx, conversation, query, readOptions)
	if err != nil {
		return messagesOutput{}, err
	}
	location, _ := resolveZone("", cfg)
	items := make([]messageItem, 0, len(result.Messages))
	clipped := false
	for _, message := range result.Messages {
		body := text.StripQuoted(message.Text)
		if shortened, wasClipped := text.CutBytes(body, maxMessageText); wasClipped {
			body = shortened
			clipped = true
		}
		items = append(items, messageItem{
			ID:         message.ID,
			Time:       formatMessageTime(message.Time, location),
			SenderName: message.SenderName,
			Text:       body,
			ReplyCount: message.ReplyCount,
		})
	}
	baseHint := ""
	if result.Truncated {
		baseHint = fmt.Sprintf("stopped after scanning %d messages; older history may exist", result.Scanned)
	}
	if clipped {
		baseHint = combineHints(baseHint, "some message text was shortened")
	}
	return fitResult(items, func(items []messageItem, truncated bool, hint string) messagesOutput {
		if items == nil {
			items = make([]messageItem, 0)
		}
		return messagesOutput{Messages: items, Truncated: truncated, Hint: hint}
	}, result.Truncated || clipped, baseHint, "lower limit to get fewer messages", true), nil
}

func candidateSummary(candidates []client.Person) string {
	const shown = 5
	parts := make([]string, 0, min(len(candidates), shown))
	for index, candidate := range candidates {
		if index >= shown {
			break
		}
		label := candidate.Name
		if candidate.Email != "" {
			label += " <" + candidate.Email + ">"
		}
		if candidate.MRI != "" {
			label += " (" + candidate.MRI + ")"
		}
		parts = append(parts, strings.TrimSpace(label))
	}
	if len(candidates) > shown {
		parts = append(parts, fmt.Sprintf("and %d more", len(candidates)-shown))
	}
	return strings.Join(parts, ", ")
}
