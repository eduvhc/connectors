package cli

import (
	"context"
	"fmt"
	"strings"

	teams "github.com/eduvhc/tms/teams"
)

func (a *App) chatsCommand(ctx context.Context, args []string) int {
	fs, asJSON := a.newFlags("chats")
	limit := fs.Int(countFlag, teams.DefaultChatLimit, "number of chats")
	if fs.Parse(args) != nil {
		return 2
	}
	chats, err := a.client(teams.DefaultConfig()).Chats(ctx, *limit)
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
			preview := oneLine(chat.LastMessage.Text, 80)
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
}
