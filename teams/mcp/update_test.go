package mcp

import (
	"context"
	"strings"
	"testing"

	"github.com/eduvhc/connectors/kit/update"
)

type stubUpdate struct{}

func (stubUpdate) Config() update.Config { return update.Config{Binary: "tms"} }

func (stubUpdate) Check(context.Context) (update.Result, error) { return update.Result{}, nil }

func (stubUpdate) Apply(context.Context) (update.Result, error) { return update.Result{}, nil }

func (stubUpdate) Rollback(context.Context) (update.Result, error) { return update.Result{}, nil }

func toolNames(options Options) string {
	var names []string
	for _, spec := range NewServer(options).Tools() {
		names = append(names, spec.Name)
	}
	return strings.Join(names, ",")
}

func TestUpdateToolsAreOptIn(t *testing.T) {
	if names := toolNames(Options{}); strings.Contains(names, "update_") {
		t.Fatalf("no updater must add no update tools: %s", names)
	}
	if names := toolNames(Options{Update: stubUpdate{}}); !strings.Contains(names, "update_check") || strings.Contains(names, "update_apply") || strings.Contains(names, "update_rollback") {
		t.Fatalf("default tools = %s", names)
	}
	if names := toolNames(Options{Update: stubUpdate{}, AllowUpdate: true}); !strings.Contains(names, "update_check,update_apply,update_rollback") {
		t.Fatalf("allowed tools = %s", names)
	}
}
