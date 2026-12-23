package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/eduvhc/connectors/kit/cliapp"
	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
)

func (a *App) messagesCommand(ctx context.Context, args []string) int {
	fs, asJSON := a.newFlags("messages")
	limit := fs.Int(countFlag, client.DefaultMessageLimit, "number of messages")
	threadRoot := fs.String(threadFlag, "", "show replies under a root message id")
	fromQuery := fs.String(fromFlag, "", "filter by sender name, email or MRI")
	scanLimit := fs.Int(scanLimitFlag, client.DefaultMessageScanLimit, "maximum messages to scan when filtering")
	cached := fs.Bool(cachedFlag, false, "read from local cache only")
	valueFlags := map[string]bool{countFlag: true, threadFlag: true, fromFlag: true, scanLimitFlag: true}
	if fs.Parse(cliapp.ReorderFlags(args, valueFlags)) != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(a.err, "usage: tms messages <conversation> [-n N] [--thread ROOT] [--from PERSON] [--scan-limit N] [--cached] [--json]")
		return 2
	}
	conversation := resolveConversationArgument(fs.Arg(0))
	cfg := client.DefaultConfig()
	return a.withService(cfg, *cached, func(service *app.Service) int {
		readOptions := app.ReadOptions{Cached: *cached}
		query := client.MessageQuery{
			Limit:      *limit,
			ThreadRoot: *threadRoot,
			ScanLimit:  *scanLimit,
		}
		if queryText := strings.TrimSpace(*fromQuery); queryText != "" {
			person, err := service.ResolvePerson(ctx, queryText, readOptions)
			if err != nil {
				var ambiguous *client.AmbiguousPersonError
				if errors.As(err, &ambiguous) {
					a.printPeopleCandidates(ambiguous.Query, ambiguous.Candidates)
					return 1
				}
				return a.readError(err)
			}
			query.FromMRI = person.MRI
		}
		result, err := service.Messages(ctx, conversation, query, readOptions)
		if err != nil {
			return a.readError(err)
		}
		if result.Truncated {
			fmt.Fprintf(a.err, "tms: warning: stopped after scanning %d messages; older history exists\n", result.Scanned)
		}
		messages := result.Messages
		if *asJSON {
			a.writeJSON(messages)
			return 0
		}
		if len(messages) == 0 {
			fmt.Fprintln(a.out, "No messages found.")
			return 0
		}
		for _, message := range messages {
			sender := message.SenderName
			if sender == "" {
				sender = message.Sender
			}
			if sender == "" {
				sender = "unknown"
			}
			header := sender
			if when := shortTime(message.Time); when != "" {
				header = when + "  " + header
			}
			if message.ID != "" {
				header += "  [" + message.ID + "]"
			}
			fmt.Fprintln(a.out, header)
			for _, line := range strings.Split(message.Text, "\n") {
				if strings.TrimSpace(line) != "" {
					fmt.Fprintln(a.out, "  "+line)
				}
			}
		}
		return 0
	})
}
