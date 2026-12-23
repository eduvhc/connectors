package main

import (
	"os"

	"github.com/eduvhc/connectors/teams/cli"
)

var version = "dev"

func main() {
	os.Exit(cli.Main(cli.ResolveVersion(version), os.Args[1:], os.Stdout, os.Stderr))
}
