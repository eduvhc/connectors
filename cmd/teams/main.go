package main

import (
	"context"
	"fmt"
	"os"

	teams "github.com/eduvhc/teams-stuff"
)

var (
	stdout = os.Stdout
	stderr = os.Stderr
)

func loginCommand() int {
	client := teams.NewClient(teams.DefaultConfig())
	if err := client.Session().Login(context.Background(), stdout); err != nil {
		fmt.Fprintln(stderr, "Teams sign-in failed:", err)
		return 1
	}
	return 0
}

func usage() {
	fmt.Fprintln(stderr, "usage: teams login|auth status|chats|channels|messages|calendar")
}

func run(args []string) int {
	command := ""
	if len(args) > 1 {
		command = args[1]
	}
	switch command {
	case "login":
		return loginCommand()
	case "auth":
		return authCommand(args[2:])
	case "chats":
		return chatsCommand(args[2:])
	case "channels":
		return channelsCommand(args[2:])
	case "messages":
		return messagesCommand(args[2:])
	case "calendar":
		return calendarCommand(args[2:])
	case "help", "-h", "--help":
		usage()
		return 0
	}
	usage()
	return 2
}

func main() {
	os.Exit(run(os.Args))
}
