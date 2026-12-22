package main

import (
	"context"
	"fmt"

	teams "github.com/eduvhc/teams-stuff"
)

func presenceCommand(ctx context.Context, args []string) int {
	args, ok := statusArgs(args, "usage: teams presence status [--json]")
	if !ok {
		return 2
	}
	fs, asJSON := newFlags("presence status")
	if fs.Parse(args) != nil {
		return 2
	}
	status, err := teams.NewClient(teams.DefaultConfig()).Presence(ctx)
	if err != nil {
		return readError(err)
	}
	if *asJSON {
		writeJSON(status)
		return 0
	}
	fmt.Fprintf(stdout, "Teams shows %s (%s)", status.Availability, status.Activity)
	if status.Forced != nil && status.Forced.Availability != "" {
		fmt.Fprintf(stdout, ", preferred %s", status.Forced.Availability)
	}
	if status.OutOfOffice {
		fmt.Fprint(stdout, ", out of office")
	}
	fmt.Fprintln(stdout)
	return 0
}
