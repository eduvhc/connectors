package main

import (
	"context"
	"fmt"
	"strings"

	teams "github.com/eduvhc/teams-stuff"
)

func chatsCommand(ctx context.Context, args []string) int {
	fs, asJSON := newFlags("chats")
	limit := fs.Int(countFlag, teams.DefaultChatLimit, "number of chats")
	if fs.Parse(args) != nil {
		return 2
	}
	chats, err := teams.NewClient(teams.DefaultConfig()).Chats(ctx, *limit)
	if err != nil {
		return readError(err)
	}
	if *asJSON {
		writeJSON(chats)
		return 0
	}
	if len(chats) == 0 {
		fmt.Fprintln(stdout, "No chats found.")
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
		fmt.Fprintln(stdout, line)
		fmt.Fprintln(stdout, "  "+chat.ID)
	}
	return 0
}
