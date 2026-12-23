package cli

import (
	"os"

	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/keepalive"
)

func presenceSource(store *keepalive.Store, events *keepalive.Events) (*keepalive.Source, error) {
	defaults, err := keepalive.ScheduleFromEnv(os.Getenv)
	if err != nil {
		return nil, err
	}
	return keepalive.NewSource(defaults, store, events), nil
}

func presenceStore() *keepalive.Store {
	return keepalive.NewStore(client.DefaultConfig().DataDir)
}
