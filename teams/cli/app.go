package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
	"github.com/eduvhc/connectors/teams/internal/keepalive"
)

const telemetryShutdownTimeout = 5 * time.Second

type Backend interface {
	Login(ctx context.Context, output io.Writer) error
	AuthStatus(ctx context.Context) client.AuthStatus
	Chats(ctx context.Context, limit int) ([]client.Conversation, error)
	Conversations(ctx context.Context, limit int) ([]client.Conversation, error)
	Channels(ctx context.Context) ([]client.Channel, error)
	Messages(ctx context.Context, conversationID string, options client.MessageOptions) ([]client.Message, error)
	QueryMessages(ctx context.Context, conversationID string, query client.MessageQuery) (client.MessageResult, error)
	Calendar(ctx context.Context, options client.CalendarOptions) ([]client.CalendarEvent, error)
	Presence(ctx context.Context) (*client.PresenceStatus, error)
	SearchPeople(ctx context.Context, query string) ([]client.Person, error)
	ResolvePerson(ctx context.Context, query string) (client.Person, error)
}

type App struct {
	out           io.Writer
	err           io.Writer
	version       string
	client        func(client.Config) Backend
	openStore     func(client.Config) (app.Store, error)
	openReadStore func(client.Config) (app.Store, error)
	controller    func(client.Config, string, client.PresencePolicy) keepalive.Stepper
}

func NewApp(version string, out, err io.Writer) *App {
	if out == nil {
		out = io.Discard
	}
	if err == nil {
		err = io.Discard
	}
	return &App{
		out:     out,
		err:     err,
		version: version,
		client: func(cfg client.Config) Backend {
			return client.NewClient(cfg)
		},
		openStore:     openSQLiteStore,
		openReadStore: openSQLiteReadOnlyStore,
		controller:    newController,
	}
}

func Main(version string, args []string, out, err io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	telemetry, _ := client.InitTelemetry(ctx, client.TelemetryOptions{ServiceVersion: version})
	code := NewApp(version, out, err).Run(ctx, args)
	if telemetry != nil {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), telemetryShutdownTimeout)
		_ = telemetry.Shutdown(shutdownCtx)
		cancel()
	}
	return code
}

func (a *App) usage(w io.Writer) {
	fmt.Fprintln(w, "usage: tms login|auth status|chats|channels|messages|calendar|presence status|run|health|events|people find|sync|cache status|cache clear|cache prune|mcp|update|version")
}

func (a *App) loginCommand(ctx context.Context) int {
	client := a.client(client.DefaultConfig())
	if err := client.Login(ctx, a.out); err != nil {
		fmt.Fprintln(a.err, "tms sign-in failed:", err)
		return 1
	}
	return 0
}

func (a *App) Run(ctx context.Context, args []string) int {
	if len(args) == 0 {
		a.usage(a.err)
		return 2
	}
	switch args[0] {
	case "login":
		return a.loginCommand(ctx)
	case "auth":
		return a.authCommand(ctx, args[1:])
	case "chats":
		return a.chatsCommand(ctx, args[1:])
	case "channels":
		return a.channelsCommand(ctx, args[1:])
	case "messages":
		return a.messagesCommand(ctx, args[1:])
	case "calendar":
		return a.calendarCommand(ctx, args[1:])
	case "presence":
		return a.presenceCommand(ctx, args[1:])
	case "people":
		return a.peopleCommand(ctx, args[1:])
	case "sync":
		return a.syncCommand(ctx, args[1:])
	case "cache":
		return a.cacheCommand(ctx, args[1:])
	case "mcp":
		return a.mcpCommand(ctx, args[1:])
	case "update":
		return Program.Command(a.version)(ctx, args[1:], a.out, a.err)
	case "version", "--version":
		fmt.Fprintln(a.out, a.version)
		return 0
	case "help", "-h", "--help":
		a.usage(a.out)
		return 0
	default:
		a.usage(a.err)
		return 2
	}
}
