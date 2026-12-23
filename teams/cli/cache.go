package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/eduvhc/connectors/kit/cliapp"
	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
	"github.com/eduvhc/connectors/teams/internal/cache/sqlite"
)

const cacheDirEnv = "TMS_CACHE_DIR"

func cachePath(cfg client.Config) string {
	if dir := strings.TrimSpace(os.Getenv(cacheDirEnv)); dir != "" {
		return filepath.Join(dir, "cache.db")
	}
	return filepath.Join(cfg.DataDir, "cache", "cache.db")
}

func openSQLiteStore(cfg client.Config) (app.Store, error) {
	return sqlite.Open(cachePath(cfg))
}

func openSQLiteReadOnlyStore(cfg client.Config) (app.Store, error) {
	return sqlite.OpenReadOnly(cachePath(cfg))
}

func (a *App) withStore(cfg client.Config, fn func(app.Store) int) int {
	store, err := a.openStore(cfg)
	if err != nil {
		return a.readError(err)
	}
	defer store.Close()
	return fn(store)
}

func (a *App) withReadStore(cfg client.Config, fn func(app.Store) int) int {
	store, err := a.openReadStore(cfg)
	if err != nil {
		return a.readError(err)
	}
	defer store.Close()
	return fn(store)
}

func (a *App) withService(cfg client.Config, cached bool, fn func(*app.Service) int) int {
	if !cached {
		return fn(app.NewService(a.client(cfg), nil))
	}
	return a.withReadStore(cfg, func(store app.Store) int {
		return fn(app.NewService(nil, store))
	})
}

func (a *App) syncCommand(ctx context.Context, args []string) int {
	fs, asJSON := a.newFlags("sync")
	conversation := fs.String(conversationFlag, "", "sync one conversation")
	conversationLimit := fs.Int(limitFlag, app.DefaultSyncConversations, "number of conversations")
	messageLimit := fs.Int(messagesFlag, app.DefaultSyncMessages, "messages per conversation")
	valueFlags := map[string]bool{conversationFlag: true, limitFlag: true, messagesFlag: true}
	if fs.Parse(cliapp.ReorderFlags(args, valueFlags)) != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(a.err, "usage: tms sync [--conversation ID] [--limit 25] [--messages 50] [--json]")
		return 2
	}
	if *conversationLimit <= 0 || *messageLimit <= 0 {
		fmt.Fprintf(a.err, readFailedFmt+"\n", "--limit and --messages must be positive")
		return 2
	}
	cfg := client.DefaultConfig()
	return a.withStore(cfg, func(store app.Store) int {
		service := app.NewService(a.client(cfg), store)
		report, err := service.Sync(ctx, app.SyncOptions{
			ConversationID:          resolveConversationArgument(strings.TrimSpace(*conversation)),
			ConversationLimit:       *conversationLimit,
			MessagesPerConversation: *messageLimit,
		})
		if err != nil {
			return a.readError(err)
		}
		if *asJSON {
			a.writeJSON(report)
		} else {
			fmt.Fprintf(a.out, "Synced %d conversations, %d messages, %d people.\n", report.Conversations, report.Messages, report.People)
		}
		for _, failure := range report.Errors {
			fmt.Fprintf(a.err, "tms sync %s: %s\n", failure.ConversationID, failure.Error)
		}
		if len(report.Errors) > 0 {
			return 1
		}
		return 0
	})
}

type clearResult struct {
	Cleared        bool   `json:"cleared"`
	ConversationID string `json:"conversationId,omitempty"`
}

func (a *App) cacheCommand(ctx context.Context, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(a.err, "usage: tms cache status [--json] | tms cache clear [--conversation ID] [--json]")
		return 2
	}
	switch args[0] {
	case statusCommand:
		return a.cacheStatusCommand(ctx, args[1:])
	case "clear":
		return a.cacheClearCommand(ctx, args[1:])
	default:
		fmt.Fprintln(a.err, "usage: tms cache status [--json] | tms cache clear [--conversation ID] [--json]")
		return 2
	}
}

func (a *App) cacheStatusCommand(ctx context.Context, args []string) int {
	fs, asJSON := a.newFlags("cache status")
	if fs.Parse(cliapp.ReorderFlags(args, nil)) != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(a.err, "usage: tms cache status [--json]")
		return 2
	}
	cfg := client.DefaultConfig()
	var status app.CacheStatus
	store, err := a.openReadStore(cfg)
	if errors.Is(err, app.ErrCacheNotFound) {
		status = app.CacheStatus{Path: cachePath(cfg)}
	} else if err != nil {
		return a.readError(err)
	} else {
		status, err = app.NewService(nil, store).Status(ctx)
		_ = store.Close()
		if err != nil {
			return a.readError(err)
		}
	}
	if *asJSON {
		a.writeJSON(status)
		return 0
	}
	fmt.Fprintf(a.out, "Cache: %s\nConversations: %d\nMessages: %d\nPeople: %d\n",
		status.Path, status.Conversations, status.Messages, status.People)
	return 0
}

func (a *App) cacheClearCommand(ctx context.Context, args []string) int {
	fs, asJSON := a.newFlags("cache clear")
	conversation := fs.String(conversationFlag, "", "clear one conversation")
	if fs.Parse(cliapp.ReorderFlags(args, map[string]bool{conversationFlag: true})) != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(a.err, "usage: tms cache clear [--conversation ID] [--json]")
		return 2
	}
	conversationID := resolveConversationArgument(strings.TrimSpace(*conversation))
	cfg := client.DefaultConfig()
	return a.withStore(cfg, func(store app.Store) int {
		if err := app.NewService(nil, store).Clear(ctx, conversationID); err != nil {
			return a.readError(err)
		}
		if *asJSON {
			a.writeJSON(clearResult{Cleared: true, ConversationID: conversationID})
			return 0
		}
		if conversationID == "" {
			fmt.Fprintln(a.out, "Cache cleared.")
		} else {
			fmt.Fprintf(a.out, "Cleared cache for %s.\n", conversationID)
		}
		return 0
	})
}
