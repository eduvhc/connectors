package mcpserver

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/eduvhc/connectors/kit/update"
)

type fakeUpdater struct {
	cfg update.Config
	err error
}

func (f fakeUpdater) Config() update.Config { return f.cfg }

func (f fakeUpdater) Check(context.Context) (update.Result, error) {
	return update.Result{LatestVersion: "0.7.0"}, f.err
}

func (f fakeUpdater) Apply(context.Context) (update.Result, error) {
	return update.Result{Updated: true, RestartRequired: true}, f.err
}

func (f fakeUpdater) Rollback(context.Context) (update.Result, error) {
	return update.Result{RolledBack: true}, f.err
}

func updateSpecs(allow bool) []ToolSpec {
	server := New(Options{Name: "test"})
	registerUpdate(server, fakeUpdater{cfg: update.Config{Binary: "tms", AllowWrite: allow}})
	return server.Tools()
}

func TestUpdateToolsGateWrites(t *testing.T) {
	specs := updateSpecs(false)
	if len(specs) != 1 || specs[0].Name != "update_check" || specs[0].Write || specs[0].Source != "tms update --check" {
		t.Fatalf("read-only specs = %+v", specs)
	}
	specs = updateSpecs(true)
	if len(specs) != 3 || specs[1].Name != "update_apply" || !specs[1].Write || specs[2].Name != "update_rollback" || !specs[2].Write {
		t.Fatalf("specs = %+v", specs)
	}
	for _, spec := range specs[1:] {
		if len(spec.Description) > 260 {
			t.Fatalf("%s description is %d bytes", spec.Name, len(spec.Description))
		}
		for _, phrase := range []string{"restarts or reconnects", "test call", "update_rollback"} {
			if !strings.Contains(spec.Description, phrase) {
				t.Fatalf("%s lacks %q: %s", spec.Name, phrase, spec.Description)
			}
		}
	}
}

func TestUpdateOptionRegistersFromConfig(t *testing.T) {
	cfg := update.Config{Binary: "tms", Getenv: func(name string) string {
		if name == "TMS_ALLOW_UPDATE" {
			return "1"
		}
		return ""
	}}
	if got := len(New(Options{Update: &cfg}).Tools()); got != 3 {
		t.Fatalf("tools = %d", got)
	}
	if got := len(New(Options{Update: &update.Config{Binary: "tms", Getenv: func(string) string { return "" }}}).Tools()); got != 1 {
		t.Fatalf("tools = %d", got)
	}
	if got := len(New(Options{}).Tools()); got != 0 {
		t.Fatalf("tools = %d", got)
	}
}

func TestUpdateErrorsReachTheModel(t *testing.T) {
	failing := fakeUpdater{err: &update.ManagedInstallError{Method: update.InstallMise, Command: "mise upgrade github:eduvhc/connectors"}}
	_, err := updateHandler(failing.Apply)(context.Background(), noInput{})
	var fault Fault
	if !errors.As(err, &fault) || !strings.Contains(fault.Message, "mise upgrade github:eduvhc/connectors") {
		t.Fatalf("error = %v", err)
	}
	result, err := updateHandler(fakeUpdater{}.Apply)(context.Background(), noInput{})
	if err != nil || !result.Updated || !result.RestartRequired {
		t.Fatalf("result = %+v, %v", result, err)
	}
}
