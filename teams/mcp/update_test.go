package mcp

import (
	"strings"
	"testing"

	"github.com/eduvhc/connectors/kit/update"
)

func toolNames(options Options) string {
	var names []string
	for _, spec := range NewServer(options).Tools() {
		names = append(names, spec.Name)
	}
	return strings.Join(names, ",")
}

func updateConfig(allow string) *update.Config {
	return &update.Config{Binary: "tms", Getenv: func(name string) string {
		if name == "TMS_ALLOW_UPDATE" {
			return allow
		}
		return ""
	}}
}

func TestUpdateToolsAreOptIn(t *testing.T) {
	if names := toolNames(Options{}); strings.Contains(names, "update_") {
		t.Fatalf("no update config must add no update tools: %s", names)
	}
	if names := toolNames(Options{Update: updateConfig("")}); !strings.Contains(names, "update_check") || strings.Contains(names, "update_apply") || strings.Contains(names, "update_rollback") {
		t.Fatalf("default tools = %s", names)
	}
	if names := toolNames(Options{Update: updateConfig("1")}); !strings.Contains(names, "update_check,update_apply,update_rollback") {
		t.Fatalf("allowed tools = %s", names)
	}
}
