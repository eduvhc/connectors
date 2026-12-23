package mcp

import (
	"context"
	"errors"

	"github.com/eduvhc/tms/internal/app"
	teams "github.com/eduvhc/tms/teams"
	toolkitmcp "github.com/eduvhc/toolkit/mcp"
)

type Backend interface {
	AuthStatus(ctx context.Context) teams.AuthStatus
	Chats(ctx context.Context, limit int) ([]teams.Conversation, error)
	Conversations(ctx context.Context, limit int) ([]teams.Conversation, error)
	Channels(ctx context.Context) ([]teams.Channel, error)
	QueryMessages(ctx context.Context, conversationID string, query teams.MessageQuery) (teams.MessageResult, error)
	Calendar(ctx context.Context, options teams.CalendarOptions) ([]teams.CalendarEvent, error)
	Presence(ctx context.Context) (*teams.PresenceStatus, error)
	SearchPeople(ctx context.Context, query string) ([]teams.Person, error)
	ResolvePerson(ctx context.Context, query string) (teams.Person, error)
}

type Options struct {
	Version       string
	Config        func() teams.Config
	Client        func(teams.Config) Backend
	OpenStore     func(teams.Config) (app.Store, error)
	OpenReadStore func(teams.Config) (app.Store, error)
	SafeError     func(error) string
	Observe       func(context.Context, toolkitmcp.ToolCall)
}

type toolset struct {
	options Options
}

func NewServer(options Options) *toolkitmcp.Server {
	if options.Config == nil {
		options.Config = teams.DefaultConfig
	}
	if options.Client == nil {
		options.Client = func(cfg teams.Config) Backend { return teams.NewClient(cfg) }
	}
	if options.OpenReadStore == nil {
		options.OpenReadStore = options.OpenStore
	}
	if options.SafeError == nil {
		options.SafeError = func(err error) string { return err.Error() }
	}
	server := toolkitmcp.New(toolkitmcp.Options{
		Name:      "tms",
		Version:   options.Version,
		ErrorText: options.SafeError,
		Observe:   options.Observe,
	})
	tools := &toolset{options: options}
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{
		Name:        "status",
		Description: "Check the stored Teams sign-in and service discovery.",
		Source:      "tms auth status",
	}, tools.status)
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{
		Name:        "chats",
		Description: "List recent Teams chats, newest first.",
		Source:      "tms chats",
	}, tools.chats)
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{
		Name:        "channels",
		Description: "Find Teams teams and channels by name.",
		Source:      "tms channels",
	}, tools.channels)
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{
		Name:        "messages",
		Description: "Read recent messages from a Teams chat or channel.",
		Source:      "tms messages",
	}, tools.messages)
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{
		Name:        "people",
		Description: "Find people in the Teams directory by name or email.",
		Source:      "tms people find",
	}, tools.people)
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{
		Name:        "calendar",
		Description: "List calendar events for a date window.",
		Source:      "tms calendar",
	}, tools.calendar)
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{
		Name:        "presence",
		Description: "Read the signed-in user's Teams presence.",
		Source:      "tms presence status",
	}, tools.presence)
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{
		Name:        "sync",
		Description: "Copy recent Teams conversations, messages and people into the local cache.",
		Source:      "tms sync",
	}, tools.sync)
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{
		Name:        "cache_status",
		Description: "Show the local cache path and row counts.",
		Source:      "tms cache status",
	}, tools.cacheStatus)
	return server
}

func (t *toolset) config() teams.Config {
	return t.options.Config()
}

func (t *toolset) backend(cfg teams.Config) Backend {
	return t.options.Client(cfg)
}

func (t *toolset) readService(cfg teams.Config, cached bool) (*app.Service, func(), error) {
	if !cached {
		return app.NewService(t.backend(cfg), nil), func() {}, nil
	}
	store, err := t.options.OpenReadStore(cfg)
	if err != nil {
		return nil, func() {}, err
	}
	return app.NewService(nil, store), func() { _ = store.Close() }, nil
}

func cacheError(err error) error {
	if errors.Is(err, app.ErrCacheNotFound) {
		return toolkitmcp.Faultf("cache not found; run tms sync first")
	}
	return err
}
