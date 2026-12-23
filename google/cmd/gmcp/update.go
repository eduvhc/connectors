package main

import (
	"context"
	"os"

	"github.com/eduvhc/connectors/kit/mcpserver"
	"github.com/eduvhc/connectors/kit/update"
)

func updateConfig(max string) update.Config {
	return update.Config{
		Repo:      "eduvhc/connectors",
		TagPrefix: "google/v",
		Binary:    "gmcp",
		Version:   version,
		Max:       max,
	}
}

func runUpdate(args []string) int {
	return update.Command(update.New(updateConfig("")))(context.Background(), args, os.Stdout, os.Stderr)
}

func registerUpdate(server *mcpserver.Server, max string, allow bool) {
	cfg := updateConfig(max)
	for _, tool := range update.Tools(update.New(cfg), update.Allowed(cfg, allow)) {
		tool.Add(server)
	}
}
