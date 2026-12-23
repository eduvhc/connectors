package cli

import (
	"fmt"
	"os"
	"time"

	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/keepalive"
)

func (a *App) presenceHealth() int {
	schedule, err := keepalive.ScheduleFromEnv(os.Getenv)
	if err != nil {
		fmt.Fprintln(a.err, "tms presence health:", err)
		return 2
	}
	store := keepalive.NewStore(client.DefaultConfig().DataDir)
	source := &keepalive.Source{Default: schedule, Store: store}
	now := time.Now()
	message, healthy := keepalive.Health(store.Load(), source.Current(now), now)
	fmt.Fprintln(a.out, message)
	if !healthy {
		return 1
	}
	return 0
}
