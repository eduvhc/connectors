package cli

import "github.com/eduvhc/connectors/kit/update"

func UpdateConfig(version string) update.Config {
	return update.Config{
		Repo:      "eduvhc/connectors",
		TagPrefix: "teams/v",
		Binary:    "tms",
		Version:   version,
	}
}
