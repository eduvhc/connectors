package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/eduvhc/tms/internal/app"
	"github.com/eduvhc/tms/internal/update"
	teams "github.com/eduvhc/tms/teams"
)

const telemetryShutdownTimeout = 5 * time.Second

type Backend interface {
	Login(ctx context.Context, output io.Writer) error
	AuthStatus(ctx context.Context) teams.AuthStatus
	Chats(ctx context.Context, limit int) ([]teams.Conversation, error)
	Conversations(ctx context.Context, limit int) ([]teams.Conversation, error)
	Channels(ctx context.Context) ([]teams.Channel, error)
	Messages(ctx context.Context, conversationID string, options teams.MessageOptions) ([]teams.Message, error)
	QueryMessages(ctx context.Context, conversationID string, query teams.MessageQuery) (teams.MessageResult, error)
	Calendar(ctx context.Context, options teams.CalendarOptions) ([]teams.CalendarEvent, error)
	Presence(ctx context.Context) (*teams.PresenceStatus, error)
	SearchPeople(ctx context.Context, query string) ([]teams.Person, error)
	ResolvePerson(ctx context.Context, query string) (teams.Person, error)
}

type App struct {
	out           io.Writer
	err           io.Writer
	version       string
	client        func(teams.Config) Backend
	openStore     func(teams.Config) (app.Store, error)
	openReadStore func(teams.Config) (app.Store, error)
	updater       func(string) UpdateService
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
		client: func(cfg teams.Config) Backend {
			return teams.NewClient(cfg)
		},
		openStore:     openSQLiteStore,
		openReadStore: openSQLiteReadOnlyStore,
		updater: func(version string) UpdateService {
			return update.New(version)
		},
	}
}

func Main(version string, args []string, out, err io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	telemetry, _ := teams.InitTelemetry(ctx, teams.TelemetryOptions{ServiceVersion: version})
	code := NewApp(version, out, err).Run(ctx, args)
	if telemetry != nil {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), telemetryShutdownTimeout)
		_ = telemetry.Shutdown(shutdownCtx)
		cancel()
	}
	return code
}

func (a *App) usage(w io.Writer) {
	fmt.Fprintln(w, "usage: tms login|auth status|chats|channels|messages|calendar|presence status|people find|sync|cache status|cache clear|mcp|update|version")
}

func (a *App) loginCommand(ctx context.Context) int {
	client := a.client(teams.DefaultConfig())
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
		return a.updateCommand(ctx, args[1:])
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
