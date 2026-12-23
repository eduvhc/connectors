package mcp

import (
	"time"

	"github.com/eduvhc/connectors/kit/clock"

	"github.com/eduvhc/connectors/kit/mcpserver"
	"github.com/eduvhc/connectors/teams/client"
)

func resolveZone(requested string, cfg client.Config) (*time.Location, error) {
	location, err := clock.Zone(requested, cfg.TimeZone, "Europe/Lisbon")
	if err != nil {
		return nil, mcpserver.Faultf("%s", err.Error())
	}
	return location, nil
}

func configNow(cfg client.Config) time.Time {
	if cfg.Now != nil {
		return cfg.Now()
	}
	return time.Now()
}

func formatMessageTime(value string, location *time.Location) string {
	return clock.Local(value, location, time.RFC3339)
}
