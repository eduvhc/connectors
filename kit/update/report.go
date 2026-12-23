package update

import (
	"fmt"
	"io"
)

func render(w io.Writer, binary string, result Result) {
	switch {
	case result.RolledBack:
		restored := result.RestoredVersion
		if restored == "" {
			restored = "the previous version"
		}
		fmt.Fprintf(w, "Rolled back %s %s -> %s.\n%s\n", binary, result.CurrentVersion, restored, restartNote(binary))
	case result.Updated:
		fmt.Fprintf(w, "Updated %s %s -> %s.\n%s Undo with '%s update --rollback'.\n", binary, result.CurrentVersion, result.LatestVersion, restartNote(binary), binary)
	case result.DevBuild:
		fmt.Fprintf(w, "Development build; latest release is %s. Install a release to update.\n", result.LatestVersion)
	case result.UpdateAvailable && result.UpdateCommand != "":
		fmt.Fprintf(w, "Update available: %s -> %s. Run: %s\n", result.CurrentVersion, result.LatestVersion, result.UpdateCommand)
	case result.UpdateAvailable:
		fmt.Fprintf(w, "Update available: %s -> %s. Run '%s update' to install it.\n", result.CurrentVersion, result.LatestVersion, binary)
	default:
		fmt.Fprintf(w, "Already up to date (%s).\n", result.CurrentVersion)
	}
}

func restartNote(binary string) string {
	return fmt.Sprintf("Running %s processes keep the old version until restarted.", binary)
}
