package main

import (
	"context"
	"fmt"
	"strings"

	teams "github.com/eduvhc/teams-stuff"
)

func channelsCommand(ctx context.Context, args []string) int {
	fs, asJSON := newFlags("channels")
	if fs.Parse(reorderFlags(args, nil)) != nil {
		return 2
	}
	filter := strings.ToLower(strings.Join(fs.Args(), " "))
	channels, err := teams.NewClient(teams.DefaultConfig()).Channels(ctx)
	if err != nil {
		return readError(err)
	}
	var filtered []teams.Channel
	for _, channel := range channels {
		if filter == "" || strings.Contains(strings.ToLower(channel.TeamName+" "+channel.DisplayName), filter) {
			filtered = append(filtered, channel)
		}
	}
	if *asJSON {
		writeJSON(filtered)
		return 0
	}
	if len(filtered) == 0 {
		fmt.Fprintln(stdout, "No channels found.")
		return 0
	}
	lastTeam := ""
	for _, channel := range filtered {
		if channel.TeamName != lastTeam {
			fmt.Fprintln(stdout, channel.TeamName)
			lastTeam = channel.TeamName
		}
		kind := channel.MembershipType
		if kind == "" {
			kind = "standard"
		}
		fmt.Fprintf(stdout, "  %s [%s]\n    %s\n", channel.DisplayName, kind, channel.ID)
	}
	return 0
}
