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

type clearResult struct {
	Cleared        bool   `json:"cleared"`
	ConversationID string `json:"conversationId,omitempty"`
}

func (a *App) cacheCommand(ctx context.Context, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(a.err, "usage: tms cache status [--json] | tms cache clear [--conversation ID] [--json] | tms cache prune [--days N] [--json]")
		return 2
	}
	switch args[0] {
	case statusCommand:
		return a.cacheStatusCommand(ctx, args[1:])
	case "clear":
		return a.cacheClearCommand(ctx, args[1:])
	case "prune":
		return a.cachePruneCommand(ctx, args[1:])
	default:
		fmt.Fprintln(a.err, "usage: tms cache status [--json] | tms cache clear [--conversation ID] [--json] | tms cache prune [--days N] [--json]")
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
			if !a.warnNotCompacted(err) {
				return a.readError(err)
			}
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
