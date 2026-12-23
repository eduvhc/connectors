package mcp

import (
	"context"
	"strings"

	"github.com/eduvhc/connectors/kit/cliapp"
	"github.com/eduvhc/connectors/kit/mcpserver"
	"github.com/eduvhc/connectors/teams/internal/app"
)

type chatsInput struct {
	Limit  int  `json:"limit,omitempty" jsonschema:"number of chats, 1 to 50"`
	Cached bool `json:"cached,omitempty" jsonschema:"read from the local cache only"`
}

type chatItem struct {
	ID                 string `json:"id"`
	Name               string `json:"name,omitempty"`
	Kind               string `json:"kind,omitempty"`
	LastMessageTime    string `json:"lastMessageTime,omitempty"`
	LastMessagePreview string `json:"lastMessagePreview,omitempty"`
}

type chatsOutput struct {
	Chats     []chatItem `json:"chats"`
	Truncated bool       `json:"truncated,omitempty"`
	Hint      string     `json:"hint,omitempty"`
}

func (t *toolset) chats(ctx context.Context, input chatsInput) (chatsOutput, error) {
	cfg := t.config()
	service, closeFn, err := t.readService(cfg, input.Cached)
	if err != nil {
		return chatsOutput{}, cacheError(err)
	}
	defer closeFn()
	limit := mcpserver.Limit(input.Limit, 10, 50)
	conversations, err := service.Chats(ctx, limit, app.ReadOptions{Cached: input.Cached})
	if err != nil {
		return chatsOutput{}, err
	}
	items := make([]chatItem, 0, len(conversations))
	for _, conversation := range conversations {
		item := chatItem{ID: conversation.ID, Kind: conversation.Kind}
		if conversation.Topic != "" {
			item.Name = conversation.Topic
		} else if len(conversation.Members) > 0 {
			item.Name = strings.Join(conversation.Members, ", ")
		}
		if conversation.LastMessage != nil {
			item.LastMessageTime = conversation.LastMessage.Time
			item.LastMessagePreview = cliapp.OneLine(conversation.LastMessage.Text, maxPreviewLetters)
		}
		items = append(items, item)
	}
	return fitResult(items, func(items []chatItem, truncated bool, hint string) chatsOutput {
		if items == nil {
			items = make([]chatItem, 0)
		}
		return chatsOutput{Chats: items, Truncated: truncated, Hint: hint}
	}, false, "", "lower limit to get fewer chats", false), nil
}
