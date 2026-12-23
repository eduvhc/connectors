package update

import (
	"fmt"
	"os"
)

func Run(program Program, version string, run func(version string) int) int {
	cfg := program.Config(version)
	if err := Prefer(cfg); err != nil {
		fmt.Fprintf(os.Stderr, "%s: could not start the updated binary, running the installed one: %v\n", program.Binary, err)
	}
	_ = os.Unsetenv(cfg.envName(reexecSuffix))
	return run(ResolveVersion(cfg.Version))
}
