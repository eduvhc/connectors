package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"

	"github.com/eduvhc/gws-mcp/internal/gws"
	"github.com/eduvhc/gws-mcp/internal/tools"
	"github.com/eduvhc/toolkit/clock"
	toolkitmcp "github.com/eduvhc/toolkit/mcp"
)

var version = "dev"

var passedEnv = []string{"HOME", "TZ", "GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE", "GOOGLE_WORKSPACE_CLI_CONFIG_DIR", "SSL_CERT_FILE", "SSL_CERT_DIR"}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "gws-mcp:", err)
		os.Exit(1)
	}
}

func run() error {
	httpAddr := flag.String("http", "", "serve Streamable HTTP on this loopback address instead of stdio")
	gwsPath := flag.String("gws", "", "path to the gws binary (default: GWS_PATH, then PATH)")
	showVersion := flag.Bool("version", false, "print the version")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return nil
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
	env := gwsEnv(credentials)

	server := toolkitmcp.New(toolkitmcp.Options{Name: "gws-mcp", Version: version, ErrorText: tools.ErrorText})
	tools.Register(server, tools.New(gws.New(path, env), location))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *httpAddr != "" {
		return server.ServeHTTP(ctx, toolkitmcp.HTTPOptions{Addr: *httpAddr, TokenEnv: "GWS_MCP_TOKEN", TokenFileEnv: "GWS_MCP_TOKEN_FILE"})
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
	path, cleanup, err := gws.TempFile("gws-credentials-*.json")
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
