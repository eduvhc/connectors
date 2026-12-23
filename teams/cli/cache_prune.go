package cli

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/eduvhc/connectors/kit/cliapp"
	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
)

func (a *App) warnNotCompacted(err error) bool {
	if !errors.Is(err, app.ErrNotCompacted) {
		return false
	}
	fmt.Fprintf(a.err, "tms: warning: %v\n", err)
	return true
}

func (a *App) cachePruneCommand(ctx context.Context, args []string) int {
	fs, asJSON := a.newFlags("cache prune")
	days := fs.Int(daysFlag, -1, "keep messages newer than this many days (default TMS_CACHE_RETENTION_DAYS, 90)")
	if fs.Parse(cliapp.ReorderFlags(args, map[string]bool{daysFlag: true})) != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(a.err, "usage: tms cache prune [--days N] [--json]")
		return 2
	}
	retention, err := app.RetentionFromEnv()
	if *days >= 0 {
		retention, err = time.Duration(*days)*24*time.Hour, nil
	}
	if err != nil {
		return a.readError(err)
	}
	if retention <= 0 {
		fmt.Fprintln(a.err, "tms cache prune: retention is 0 days; use tms cache clear to remove everything")
		return 2
	}
	return a.withStore(client.DefaultConfig(), func(store app.Store) int {
		report, err := app.NewService(nil, store).Prune(ctx, retention)
		if err != nil && !a.warnNotCompacted(err) {
			return a.readError(err)
		}
		if *asJSON {
			a.writeJSON(report)
			return 0
		}
		fmt.Fprintf(a.out, "Pruned %d messages, %d conversations, %d people.\n", report.Messages, report.Conversations, report.People)
		return 0
	})
}
