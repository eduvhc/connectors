package cli

import (
	"context"
	"fmt"

	"github.com/eduvhc/connectors/teams/client"
)

func (a *App) authCommand(ctx context.Context, args []string) int {
	args, ok := a.statusArgs(args, "usage: tms auth status [--json]")
	if !ok {
		return 2
	}
	fs, asJSON := a.newFlags("auth status")
	if fs.Parse(args) != nil {
		return 2
	}
	status := a.client(client.DefaultConfig()).AuthStatus(ctx)
	if *asJSON {
		a.writeJSON(status)
	} else {
		if status.SignedIn {
			if status.User != "" {
				fmt.Fprintln(a.out, "Signed in as "+status.User)
			} else {
				fmt.Fprintln(a.out, "Signed in")
			}
		} else {
			fmt.Fprintln(a.out, "Not signed in")
		}
		for _, audience := range status.Audiences {
			if audience.OK {
				fmt.Fprintf(a.out, "%s ok\n", audience.Resource)
			} else {
				fmt.Fprintf(a.out, "%s failed: %s\n", audience.Resource, audience.Error)
			}
		}
		if status.AuthzOK {
			fmt.Fprintf(a.out, "authz ok (region %s, chat %s)\n", status.Region, status.ChatService)
		} else if status.AuthzError != "" {
			fmt.Fprintln(a.out, "authz failed:", status.AuthzError)
		}
		if status.RenewsAutomatically {
			fmt.Fprintln(a.out, "sign-in renews automatically on use; no background calls")
		} else if status.NeedsLogin {
			fmt.Fprintln(a.out, "sign-in needs 'tms login'")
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
