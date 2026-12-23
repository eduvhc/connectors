package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/eduvhc/connectors/kit/cliapp"
	"github.com/eduvhc/connectors/teams/client"
)

func (a *App) channelsCommand(ctx context.Context, args []string) int {
	fs, asJSON := a.newFlags("channels")
	if fs.Parse(cliapp.ReorderFlags(args, nil)) != nil {
		return 2
	}
	filter := strings.ToLower(strings.Join(fs.Args(), " "))
	channels, err := a.client(client.DefaultConfig()).Channels(ctx)
	if err != nil {
		return a.readError(err)
	}
	var filtered []client.Channel
	for _, channel := range channels {
		if filter == "" || strings.Contains(strings.ToLower(channel.TeamName+" "+channel.DisplayName), filter) {
			filtered = append(filtered, channel)
		}
	}
	if *asJSON {
		a.writeJSON(filtered)
		return 0
	}
	if len(filtered) == 0 {
		fmt.Fprintln(a.out, "No channels found.")
		return 0
	}
	lastTeam := ""
	for _, channel := range filtered {
		if channel.TeamName != lastTeam {
			fmt.Fprintln(a.out, channel.TeamName)
			lastTeam = channel.TeamName
		}
		kind := channel.MembershipType
		if kind == "" {
			kind = "standard"
		}
		fmt.Fprintf(a.out, "  %s [%s]\n    %s\n", channel.DisplayName, kind, channel.ID)
	}
	return 0
}
