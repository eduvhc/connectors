package mcp

import (
	"os"
	"strings"
	"time"

	teams "github.com/eduvhc/tms/teams"
	toolkitmcp "github.com/eduvhc/toolkit/mcp"
)

func resolveZone(requested string, cfg teams.Config) (*time.Location, error) {
	requested = strings.TrimSpace(requested)
	if requested != "" {
		location, err := time.LoadLocation(requested)
		if err != nil {
			return nil, toolkitmcp.Faultf("timezone must be an IANA time zone, got %q", requested)
		}
		return location, nil
	}
	candidates := []string{strings.TrimPrefix(os.Getenv("TZ"), ":"), strings.TrimSpace(cfg.TimeZone)}
	for _, candidate := range candidates {
		if candidate == "" || candidate == "Local" {
			continue
		}
		if location, err := time.LoadLocation(candidate); err == nil {
			return location, nil
		}
	}
	location, _ := time.LoadLocation("Europe/Lisbon")
	return location, nil
}

func configNow(cfg teams.Config) time.Time {
	if cfg.Now != nil {
		return cfg.Now()
	}
	return time.Now()
}

func formatMessageTime(value string, location *time.Location) string {
	if value == "" || location == nil {
		return value
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return value
	}
	return parsed.In(location).Format(time.RFC3339)
}
