package main

import (
	"context"
	"fmt"
	"strings"

	teams "github.com/eduvhc/teams-stuff"
)

func messagesCommand(ctx context.Context, args []string) int {
	fs, asJSON := newFlags("messages")
	limit := fs.Int(countFlag, teams.DefaultMessageLimit, "number of messages")
	threadRoot := fs.String(threadFlag, "", "show replies under a root message id")
	if fs.Parse(reorderFlags(args, map[string]bool{countFlag: true, threadFlag: true})) != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(stderr, "usage: teams messages <conversation> [-n N] [--thread ROOT] [--json]")
		return 2
	}
	conversation := resolveConversationArgument(fs.Arg(0))
	messages, err := teams.NewClient(teams.DefaultConfig()).Messages(ctx, conversation, teams.MessageOptions{
		Limit:      *limit,
		ThreadRoot: *threadRoot,
	})
	if err != nil {
		return readError(err)
	}
	if *asJSON {
		writeJSON(messages)
		return 0
	}
	if len(messages) == 0 {
		fmt.Fprintln(stdout, "No messages found.")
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
		fmt.Fprintln(stdout, header)
		for _, line := range strings.Split(message.Text, "\n") {
			if strings.TrimSpace(line) != "" {
				fmt.Fprintln(stdout, "  "+line)
			}
		}
	}
	return 0
}
