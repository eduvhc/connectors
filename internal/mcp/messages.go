package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/eduvhc/tms/internal/app"
	teams "github.com/eduvhc/tms/teams"
	toolkitmcp "github.com/eduvhc/toolkit/mcp"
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
		return messagesOutput{}, toolkitmcp.Faultf("conversation is required; pass a conversation id or Teams link")
	}
	cfg := t.config()
	service, closeFn, err := t.readService(cfg, input.Cached)
	if err != nil {
		return messagesOutput{}, cacheError(err)
	}
	defer closeFn()
	readOptions := app.ReadOptions{Cached: input.Cached}
	query := teams.MessageQuery{
		Limit:      boundedLimit(input.Limit, 20, 50),
		ThreadRoot: strings.TrimSpace(input.Thread),
		ScanLimit:  teams.DefaultMessageScanLimit,
	}
	if from := strings.TrimSpace(input.From); from != "" {
		person, resolveErr := service.ResolvePerson(ctx, from, readOptions)
		if resolveErr != nil {
			var ambiguous *teams.AmbiguousPersonError
			if errors.As(resolveErr, &ambiguous) {
				return messagesOutput{}, toolkitmcp.Faultf("from %q matches more than one person; retry with an email or MRI: %s", input.From, candidateSummary(ambiguous.Candidates))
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
		text := cleanMessageText(message.Text)
		if shortened, wasClipped := clipText(text, maxMessageText); wasClipped {
			text = shortened
			clipped = true
		}
		items = append(items, messageItem{
			ID:         message.ID,
			Time:       formatMessageTime(message.Time, location),
			SenderName: message.SenderName,
			Text:       text,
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

func candidateSummary(candidates []teams.Person) string {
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

func cleanMessageText(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if isQuoteOrSignatureStart(trimmed) {
			break
		}
		kept = append(kept, strings.TrimRight(line, " \t"))
	}
	for len(kept) > 1 && strings.TrimSpace(kept[len(kept)-1]) == "" {
		kept = kept[:len(kept)-1]
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}

func isQuoteOrSignatureStart(line string) bool {
	if line == "" {
		return false
	}
	if strings.HasPrefix(line, ">") {
		return true
	}
	lower := strings.ToLower(line)
	if lower == "--" || strings.HasPrefix(lower, "sent from my ") || strings.HasPrefix(lower, "get outlook for ") {
		return true
	}
	if strings.HasPrefix(lower, "-----original message-----") || strings.HasPrefix(lower, "________________________________") {
		return true
	}
	return strings.HasPrefix(lower, "on ") && strings.HasSuffix(lower, " wrote:")
}
