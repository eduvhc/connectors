package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/eduvhc/connectors/kit/cliapp"
	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
)

func (a *App) chatsCommand(ctx context.Context, args []string) int {
	fs, asJSON := a.newFlags("chats")
	limit := fs.Int(countFlag, client.DefaultChatLimit, "number of chats")
	cached := fs.Bool(cachedFlag, false, "read from local cache only")
	if fs.Parse(args) != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(a.err, "usage: tms chats [-n 50] [--cached] [--json]")
		return 2
	}
	cfg := client.DefaultConfig()
	return a.withService(cfg, *cached, func(service *app.Service) int {
		chats, err := service.Chats(ctx, *limit, app.ReadOptions{Cached: *cached})
		if err != nil {
			return a.readError(err)
		}
		if *asJSON {
			a.writeJSON(chats)
			return 0
		}
		if len(chats) == 0 {
			fmt.Fprintln(a.out, "No chats found.")
			return 0
		}
		for _, chat := range chats {
			name := chat.Topic
			if name == "" && len(chat.Members) > 0 {
				name = strings.Join(chat.Members, ", ")
			}
			if name == "" {
				name = chat.ID
			}
			line := name
			if chat.LastMessage != nil {
				preview := cliapp.OneLine(chat.LastMessage.Text, 80)
				if when := shortTime(chat.LastMessage.Time); when != "" {
					line = when + "  " + line
				}
				if preview != "" {
					line += "  | " + preview
				}
			}
			fmt.Fprintln(a.out, line)
			fmt.Fprintln(a.out, "  "+chat.ID)
		}
		return 0
	})
}
