package update

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/eduvhc/connectors/kit/cliapp"
)

type CommandFunc func(ctx context.Context, args []string, out, errOut io.Writer) int

func Command(service Service) CommandFunc {
	return func(ctx context.Context, args []string, out, errOut io.Writer) int {
		binary := service.Config().Binary
		usage := fmt.Sprintf("usage: %s update [--check | --rollback] [--json]", binary)
		fs := flag.NewFlagSet("update", flag.ContinueOnError)
		fs.SetOutput(errOut)
		asJSON := fs.Bool("json", false, "print JSON")
		checkOnly := fs.Bool("check", false, "check for an update without installing it")
		rollback := fs.Bool("rollback", false, "restore the previous binary")
		if fs.Parse(cliapp.ReorderFlags(args, nil)) != nil {
			return 2
		}
		if fs.NArg() != 0 || (*checkOnly && *rollback) {
			fmt.Fprintln(errOut, usage)
			return 2
		}
		var result Result
		var err error
		switch {
		case *checkOnly:
			result, err = service.Check(ctx)
		case *rollback:
			result, err = service.Rollback(ctx)
		default:
			result, err = service.Apply(ctx)
		}
		if err != nil {
			var managed *ManagedInstallError
			if *asJSON && errors.As(err, &managed) {
				_ = cliapp.WriteJSON(out, result)
				return 1
			}
			fmt.Fprintf(errOut, "%s update failed: %v\n", binary, err)
			return 1
		}
		if *asJSON {
			if err := cliapp.WriteJSON(out, result); err != nil {
				fmt.Fprintf(errOut, "%s update failed: %v\n", binary, err)
				return 1
			}
			return 0
		}
		render(out, binary, result)
		return 0
	}
}
