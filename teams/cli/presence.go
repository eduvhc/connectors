package cli

import (
	"context"
	"fmt"

	"github.com/eduvhc/connectors/teams/client"
)

func (a *App) presenceCommand(ctx context.Context, args []string) int {
	if len(args) > 0 {
		switch args[0] {
		case "run":
			return a.presenceRun(ctx, args[1:])
		case "health":
			return a.presenceHealth()
		case "events":
			return a.presenceEvents(args[1:])
		}
	}
	args, ok := a.statusArgs(args, presenceUsage)
	if !ok {
		return 2
	}
	fs, asJSON := a.newFlags("presence status")
	if fs.Parse(args) != nil {
		return 2
	}
	status, err := a.client(client.DefaultConfig()).Presence(ctx)
	if err != nil {
		return a.readError(err)
	}
	if *asJSON {
		a.writeJSON(status)
		return 0
	}
	fmt.Fprintf(a.out, "Teams shows %s (%s)", status.Availability, status.Activity)
	if status.Forced != nil && status.Forced.Availability != "" {
		fmt.Fprintf(a.out, ", preferred %s", status.Forced.Availability)
	}
	if status.OutOfOffice {
		fmt.Fprint(a.out, ", out of office")
	}
	fmt.Fprintln(a.out)
	return 0
}
