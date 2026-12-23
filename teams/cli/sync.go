package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/eduvhc/connectors/kit/cliapp"
	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
)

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
	retention, err := app.RetentionFromEnv()
	if err != nil {
		return a.readError(err)
	}
	cfg := client.DefaultConfig()
	return a.withStore(cfg, func(store app.Store) int {
		service := app.NewService(a.client(cfg), store)
		report, err := service.Sync(ctx, app.SyncOptions{
			ConversationID:          resolveConversationArgument(strings.TrimSpace(*conversation)),
			ConversationLimit:       *conversationLimit,
			MessagesPerConversation: *messageLimit,
			Retention:               retention,
		})
		if err != nil {
			return a.readError(err)
		}
		if *asJSON {
			a.writeJSON(report)
		} else {
			fmt.Fprintf(a.out, "Synced %d conversations, %d messages, %d people.\n", report.Conversations, report.Messages, report.People)
		}
		for _, warning := range report.Warnings {
			fmt.Fprintf(a.err, "tms sync: warning: %s\n", warning)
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
