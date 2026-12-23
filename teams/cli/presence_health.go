package cli

import (
	"fmt"
	"time"

	"github.com/eduvhc/connectors/teams/internal/keepalive"
)

func (a *App) presenceHealth() int {
	store := presenceStore()
	source, err := presenceSource(store, nil)
	if err != nil {
		fmt.Fprintln(a.err, "tms presence health:", err)
		return 2
	}
	now := time.Now()
	message, healthy := keepalive.Health(store.Load(), source.Current(now), now)
	fmt.Fprintln(a.out, message)
	if !healthy {
		return 1
	}
	return 0
}
