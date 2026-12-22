package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	teams "github.com/eduvhc/teams-stuff"
)

const telemetryShutdownTimeout = 5 * time.Second

var (
	stdout  = os.Stdout
	stderr  = os.Stderr
	version = "dev"
)

func loginCommand(ctx context.Context) int {
	client := teams.NewClient(teams.DefaultConfig())
	if err := client.Session().Login(ctx, stdout); err != nil {
		fmt.Fprintln(stderr, "Teams sign-in failed:", err)
		return 1
	}
	return 0
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "usage: teams login|auth status|chats|channels|messages|calendar|presence status|version")
}

func run(ctx context.Context, args []string) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	switch args[0] {
	case "login":
		return loginCommand(ctx)
	case "auth":
		return authCommand(ctx, args[1:])
	case "chats":
		return chatsCommand(ctx, args[1:])
	case "channels":
		return channelsCommand(ctx, args[1:])
	case "messages":
		return messagesCommand(ctx, args[1:])
	case "calendar":
		return calendarCommand(ctx, args[1:])
	case "presence":
		return presenceCommand(ctx, args[1:])
	case "version", "--version":
		fmt.Fprintln(stdout, version)
		return 0
	case "help", "-h", "--help":
		usage(stdout)
		return 0
	default:
		usage(stderr)
		return 2
	}
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	telemetry, _ := teams.InitTelemetry(ctx, teams.TelemetryOptions{ServiceVersion: version})
	code := run(ctx, os.Args[1:])
	if telemetry != nil {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), telemetryShutdownTimeout)
		_ = telemetry.Shutdown(shutdownCtx)
		cancel()
	}
	os.Exit(code)
}
