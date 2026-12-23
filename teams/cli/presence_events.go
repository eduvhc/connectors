package cli

import (
	"fmt"
	"strconv"

	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/keepalive"
)

const defaultEventCount = 20

func (a *App) presenceEvents(args []string) int {
	count := defaultEventCount
	if len(args) > 0 {
		parsed, err := strconv.Atoi(args[0])
		if err != nil || parsed < 1 {
			fmt.Fprintln(a.err, presenceUsage)
			return 2
		}
		count = parsed
	}
	for _, line := range keepalive.Tail(keepalive.NewStore(client.DefaultConfig().DataDir).EventsPath(), count) {
		fmt.Fprintln(a.out, line)
	}
	return 0
}
