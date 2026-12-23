package cli

import (
	"bytes"
	"context"
	"errors"

	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
)

type cliHarness struct {
	app         *App
	out         bytes.Buffer
	err         bytes.Buffer
	storeCalls  int
	clientCalls int
}

func newHarness(backend *fakeBackend, store app.Store) *cliHarness {
	harness := &cliHarness{}
	harness.app = NewApp("test", &harness.out, &harness.err)
	harness.app.client = func(client.Config) Backend {
		harness.clientCalls++
		return backend
	}
	open := func(client.Config) (app.Store, error) {
		harness.storeCalls++
		if store == nil {
			return nil, errors.New("unexpected cache access")
		}
		return store, nil
	}
	harness.app.openStore = open
	harness.app.openReadStore = open
	return harness
}

func (h *cliHarness) run(args ...string) int {
	h.out.Reset()
	h.err.Reset()
	return h.app.Run(context.Background(), args)
}
