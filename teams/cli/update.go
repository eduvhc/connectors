package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/eduvhc/connectors/kit/cliapp"
	"github.com/eduvhc/connectors/teams/internal/update"
)

type UpdateService interface {
	Check(ctx context.Context) (update.Result, error)
	Update(ctx context.Context) (update.Result, error)
}

func (a *App) updateCommand(ctx context.Context, args []string) int {
	fs, asJSON := a.newFlags("update")
	checkOnly := fs.Bool(checkFlag, false, "check for an update without installing it")
	if fs.Parse(cliapp.ReorderFlags(args, nil)) != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(a.err, "usage: tms update [--check] [--json]")
		return 2
	}
	service := a.updater(a.version)
	var result update.Result
	var err error
	if *checkOnly {
		result, err = service.Check(ctx)
	} else {
		result, err = service.Update(ctx)
	}
	if err != nil {
		var managed *update.ManagedInstallError
		if *asJSON && errors.As(err, &managed) {
			a.writeJSON(result)
			return 1
		}
		fmt.Fprintf(a.err, "tms update failed: %v\n", err)
		return 1
	}
	if *asJSON {
		a.writeJSON(result)
		return 0
	}
	switch {
	case result.Updated:
		fmt.Fprintf(a.out, "Updated tms %s -> %s.\n", result.CurrentVersion, result.LatestVersion)
	case result.DevBuild:
		fmt.Fprintf(a.out, "Development build; latest release is %s. Install a release to update.\n", result.LatestVersion)
	case result.UpdateAvailable:
		if result.UpdateCommand != "" {
			fmt.Fprintf(a.out, "Update available: %s -> %s. Run: %s\n", result.CurrentVersion, result.LatestVersion, result.UpdateCommand)
		} else {
			fmt.Fprintf(a.out, "Update available: %s -> %s. Run 'tms update' to install it.\n", result.CurrentVersion, result.LatestVersion)
		}
	default:
		fmt.Fprintf(a.out, "Already up to date (%s).\n", result.CurrentVersion)
	}
	return 0
}
