package main

import (
	"context"
	"fmt"

	teams "github.com/eduvhc/teams-stuff"
)

func authCommand(ctx context.Context, args []string) int {
	args, ok := statusArgs(args, "usage: teams auth status [--json]")
	if !ok {
		return 2
	}
	fs, asJSON := newFlags("auth status")
	if fs.Parse(args) != nil {
		return 2
	}
	status := teams.NewClient(teams.DefaultConfig()).AuthStatus(ctx)
	if *asJSON {
		writeJSON(status)
	} else {
		if status.SignedIn {
			if status.User != "" {
				fmt.Fprintln(stdout, "Signed in as "+status.User)
			} else {
				fmt.Fprintln(stdout, "Signed in")
			}
		} else {
			fmt.Fprintln(stdout, "Not signed in")
		}
		for _, audience := range status.Audiences {
			if audience.OK {
				fmt.Fprintf(stdout, "%s ok\n", audience.Resource)
			} else {
				fmt.Fprintf(stdout, "%s failed: %s\n", audience.Resource, audience.Error)
			}
		}
		if status.AuthzOK {
			fmt.Fprintf(stdout, "authz ok (region %s, chat %s)\n", status.Region, status.ChatService)
		} else if status.AuthzError != "" {
			fmt.Fprintln(stdout, "authz failed:", status.AuthzError)
		}
		if status.RenewsAutomatically {
			fmt.Fprintln(stdout, "sign-in renews automatically on use; no background calls")
		} else if status.NeedsLogin {
			fmt.Fprintln(stdout, "sign-in needs 'teams login'")
		}
	}
	if !status.SignedIn || !status.AuthzOK {
		return 1
	}
	for _, audience := range status.Audiences {
		if !audience.OK {
			return 1
		}
	}
	return 0
}
