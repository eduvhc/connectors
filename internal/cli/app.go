package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	teams "github.com/eduvhc/tms/teams"
)

const telemetryShutdownTimeout = 5 * time.Second

type App struct {
	out     io.Writer
	err     io.Writer
	version string
	client  func(teams.Config) *teams.Client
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
		client: func(cfg teams.Config) *teams.Client {
			return teams.NewClient(cfg)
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
	fmt.Fprintln(w, "usage: tms login|auth status|chats|channels|messages|calendar|presence status|version")
}

func (a *App) loginCommand(ctx context.Context) int {
	client := a.client(teams.DefaultConfig())
	if err := client.Session().Login(ctx, a.out); err != nil {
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
