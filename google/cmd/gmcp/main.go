package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"

	"github.com/eduvhc/connectors/google/client"
	"github.com/eduvhc/connectors/google/mcp"
	"github.com/eduvhc/connectors/kit/cliapp"
	"github.com/eduvhc/connectors/kit/clock"
	"github.com/eduvhc/connectors/kit/mcpserver"
	"github.com/eduvhc/connectors/kit/update"
)

var version = "dev"

var program = update.Program{Repo: "eduvhc/connectors", TagPrefix: "google/v", Binary: "gmcp"}

var passedEnv = []string{"HOME", "TZ", "GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE", "GOOGLE_WORKSPACE_CLI_CONFIG_DIR", "SSL_CERT_FILE", "SSL_CERT_DIR"}

const usage = `gmcp: Google Workspace for agents, over the gws CLI.

Usage:
  gmcp mcp [--http ADDR] [--gws PATH] [--allow-update] [--update-max VERSION]
                                        serve the MCP tools over stdio, or Streamable HTTP
  gmcp update [--check | --rollback] [--json]
                                        update gmcp from its GitHub release, or undo that
  gmcp version                          print the version
`

func main() {
	os.Exit(update.Run(program, version, func(version string) int {
		err := run(os.Args[1:], version)
		var code errExit
		switch {
		case err == nil:
			return 0
		case errors.As(err, &code):
			return int(code)
		}
		fmt.Fprintln(os.Stderr, "gmcp:", err)
		return 1
	}))
}

type errExit int

func (e errExit) Error() string { return fmt.Sprintf("exit status %d", int(e)) }

func run(args []string, version string) error {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return errors.New("a command is required")
	}
	switch args[0] {
	case "mcp":
		return serve(args[1:], version)
	case "update":
		if code := program.Command(version)(context.Background(), args[1:], os.Stdout, os.Stderr); code != 0 {
			return errExit(code)
		}
		return nil
	case "version", "--version", "-version":
		fmt.Println(version)
		return nil
	case "help", "--help", "-h":
		fmt.Print(usage)
		return nil
	}
	fmt.Fprint(os.Stderr, usage)
	return fmt.Errorf("unknown command %q", args[0])
}

func serve(args []string, version string) error {
	flags := flag.NewFlagSet("mcp", flag.ContinueOnError)
	httpAddr := flags.String("http", "", "serve Streamable HTTP on this loopback address instead of stdio")
	gwsPath := flags.String("gws", "", "path to the gws binary (default: GWS_PATH, then PATH)")
	updates := update.BindFlags(flags, program)
	valueFlags := updates.ValueFlags()
	valueFlags["http"], valueFlags["gws"] = true, true
	if err := flags.Parse(cliapp.ReorderFlags(args, valueFlags)); err != nil {
		return err
	}
	path, err := findGWS(*gwsPath)
	if err != nil {
		return err
	}
	location, err := clock.Zone("", "Europe/Lisbon")
	if err != nil {
		return err
	}
	credentials, cleanup, err := credentialsFile()
	if err != nil {
		return err
	}
	defer cleanup()

	updateConfig := updates.Config(version)
	server := mcpserver.New(mcpserver.Options{Name: "gmcp", Version: version, ErrorText: mcp.ErrorText, Update: &updateConfig})
	mcp.Register(server, mcp.New(client.New(path, gwsEnv(credentials)), location))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *httpAddr != "" {
		return server.ServeHTTP(ctx, mcpserver.HTTPOptions{Addr: *httpAddr, TokenEnv: "GMCP_TOKEN", TokenFileEnv: "GMCP_TOKEN_FILE"})
	}
	return server.ServeStdio(ctx)
}

func findGWS(flagValue string) (string, error) {
	for _, candidate := range []string{flagValue, os.Getenv("GWS_PATH")} {
		if candidate != "" {
			return candidate, nil
		}
	}
	path, err := exec.LookPath("gws")
	if err != nil {
		return "", fmt.Errorf("gws not found: set GWS_PATH or --gws")
	}
	return path, nil
}

func credentialsFile() (string, func(), error) {
	content := strings.TrimSpace(os.Getenv("GOOGLE_WORKSPACE_CREDENTIALS"))
	if content == "" {
		return os.Getenv("GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE"), func() {}, nil
	}
	path, cleanup, err := client.TempFile("gmcp-credentials-*.json")
	if err != nil {
		return "", nil, err
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		cleanup()
		return "", nil, err
	}
	return path, cleanup, nil
}

func gwsEnv(credentials string) []string {
	var env []string
	for _, name := range passedEnv {
		if name == "GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE" {
			continue
		}
		if value, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+value)
		}
	}
	if credentials != "" {
		env = append(env, "GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE="+credentials)
	}
	if _, ok := os.LookupEnv("HOME"); !ok {
		env = append(env, "HOME="+os.TempDir())
	}
	return env
}
