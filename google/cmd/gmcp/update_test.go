package main

import (
	"strings"
	"testing"

	"github.com/eduvhc/connectors/kit/mcpserver"
)

func registered(t *testing.T, allow bool) string {
	t.Helper()
	server := mcpserver.New(mcpserver.Options{Name: "gmcp"})
	registerUpdate(server, "", allow)
	var names []string
	for _, spec := range server.Tools() {
		names = append(names, spec.Name)
	}
	return strings.Join(names, ",")
}

func TestUpdateConfigNamesTheGoogleRelease(t *testing.T) {
	cfg := updateConfig("0.3")
	if cfg.Repo != "eduvhc/connectors" || cfg.TagPrefix != "google/v" || cfg.Binary != "gmcp" || cfg.Max != "0.3" {
		t.Fatalf("config = %+v", cfg)
	}
}

func TestUpdateToolsAreOptIn(t *testing.T) {
	t.Setenv("GMCP_ALLOW_UPDATE", "")
	if got := registered(t, false); got != "update_check" {
		t.Fatalf("default tools = %s", got)
	}
	if got := registered(t, true); got != "update_check,update_apply,update_rollback" {
		t.Fatalf("allowed tools = %s", got)
	}
	t.Setenv("GMCP_ALLOW_UPDATE", "1")
	if got := registered(t, false); !strings.Contains(got, "update_apply") {
		t.Fatalf("env must allow updates: %s", got)
	}
}
