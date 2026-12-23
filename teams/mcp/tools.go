package mcp

import (
	"context"
	"errors"
	"strings"

	"github.com/eduvhc/connectors/kit/cliapp"
	"github.com/eduvhc/connectors/kit/mcpserver"
	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
)

type noInput struct{}

func (t *toolset) status(ctx context.Context, _ noInput) (client.AuthStatus, error) {
	return t.backend(t.config()).AuthStatus(ctx), nil
}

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

type channelsInput struct {
	Filter string `json:"filter,omitempty" jsonschema:"part of the team or channel name"`
}

type channelItem struct {
	ID             string `json:"id"`
	Team           string `json:"team,omitempty"`
	Name           string `json:"name"`
	MembershipType string `json:"membershipType,omitempty"`
}

type channelsOutput struct {
	Channels  []channelItem `json:"channels"`
	Truncated bool          `json:"truncated,omitempty"`
	Hint      string        `json:"hint,omitempty"`
}

func (t *toolset) channels(ctx context.Context, input channelsInput) (channelsOutput, error) {
	channels, err := t.backend(t.config()).Channels(ctx)
	if err != nil {
		return channelsOutput{}, err
	}
	filter := strings.ToLower(strings.TrimSpace(input.Filter))
	items := make([]channelItem, 0, len(channels))
	for _, channel := range channels {
		if filter != "" && !strings.Contains(strings.ToLower(channel.TeamName+" "+channel.DisplayName), filter) {
			continue
		}
		items = append(items, channelItem{
			ID:             channel.ID,
			Team:           channel.TeamName,
			Name:           channel.DisplayName,
			MembershipType: channel.MembershipType,
		})
	}
	return fitResult(items, func(items []channelItem, truncated bool, hint string) channelsOutput {
		if items == nil {
			items = make([]channelItem, 0)
		}
		return channelsOutput{Channels: items, Truncated: truncated, Hint: hint}
	}, false, "", "add a filter or narrow the name", false), nil
}

type peopleInput struct {
	Query string `json:"query" jsonschema:"name or email to search for"`
}

type peopleOutput struct {
	People    []client.Person `json:"people"`
	Truncated bool            `json:"truncated,omitempty"`
	Hint      string          `json:"hint,omitempty"`
}

func (t *toolset) people(ctx context.Context, input peopleInput) (peopleOutput, error) {
	query := strings.TrimSpace(input.Query)
	if query == "" {
		return peopleOutput{}, mcpserver.Faultf("query is required; pass a name or email")
	}
	cfg := t.config()
	people, err := app.NewService(t.backend(cfg), nil).People(ctx, query, app.ReadOptions{})
	if err != nil {
		return peopleOutput{}, err
	}
	truncated := false
	hint := ""
	if len(people) > maxPeople {
		people = people[:maxPeople]
		truncated = true
		hint = "refine the query to see fewer people"
	}
	items := append([]client.Person(nil), people...)
	return fitResult(items, func(items []client.Person, truncated bool, hint string) peopleOutput {
		if items == nil {
			items = make([]client.Person, 0)
		}
		return peopleOutput{People: items, Truncated: truncated, Hint: hint}
	}, truncated, hint, "refine the query to see fewer people", false), nil
}

type presenceOutput struct {
	Availability string                   `json:"availability"`
	Activity     string                   `json:"activity"`
	DeviceType   string                   `json:"deviceType,omitempty"`
	Forced       *client.PresenceOverride `json:"forced,omitempty"`
	OutOfOffice  bool                     `json:"outOfOffice"`
}

func (t *toolset) presence(ctx context.Context, _ noInput) (presenceOutput, error) {
	status, err := t.backend(t.config()).Presence(ctx)
	if err != nil {
		return presenceOutput{}, err
	}
	if status == nil {
		return presenceOutput{}, mcpserver.Faultf("presence is unavailable")
	}
	return presenceOutput{
		Availability: status.Availability,
		Activity:     status.Activity,
		DeviceType:   status.DeviceType,
		Forced:       status.Forced,
		OutOfOffice:  status.OutOfOffice,
	}, nil
}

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

func (t *toolset) cacheStatus(ctx context.Context, _ noInput) (app.CacheStatus, error) {
	if t.options.OpenReadStore == nil {
		return app.CacheStatus{}, mcpserver.Faultf("local cache is not configured")
	}
	store, err := t.options.OpenReadStore(t.config())
	if err != nil {
		if errors.Is(err, app.ErrCacheNotFound) {
			return app.CacheStatus{}, mcpserver.Faultf("cache not found; run tms sync first")
		}
		return app.CacheStatus{}, err
	}
	defer store.Close()
	return app.NewService(nil, store).Status(ctx)
}
