package mcp

import (
	"time"

	"github.com/eduvhc/toolkit/clock"

	teams "github.com/eduvhc/tms/teams"
	toolkitmcp "github.com/eduvhc/toolkit/mcp"
)

func resolveZone(requested string, cfg teams.Config) (*time.Location, error) {
	location, err := clock.Zone(requested, cfg.TimeZone, "Europe/Lisbon")
	if err != nil {
		return nil, toolkitmcp.Faultf("%s", err.Error())
	}
	return location, nil
}

func configNow(cfg teams.Config) time.Time {
	if cfg.Now != nil {
		return cfg.Now()
	}
	return time.Now()
}

func formatMessageTime(value string, location *time.Location) string {
	return clock.Local(value, location, time.RFC3339)
}
