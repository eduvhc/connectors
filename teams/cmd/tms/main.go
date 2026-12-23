package main

import (
	"os"

	"github.com/eduvhc/connectors/kit/update"
	"github.com/eduvhc/connectors/teams/cli"
)

var version = "dev"

func main() {
	os.Exit(update.Run(cli.Program, version, func(version string) int {
		return cli.Main(version, os.Args[1:], os.Stdout, os.Stderr)
	}))
}
