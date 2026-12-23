package update

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/eduvhc/connectors/kit/mcpserver"
)

func toolNames(tools []Tool) []string {
	var names []string
	for _, tool := range tools {
		names = append(names, tool.Spec.Name)
	}
	return names
}

func TestToolsGateWritesByAllowFlag(t *testing.T) {
	service := &fakeService{}
	if got := strings.Join(toolNames(Tools(service, false)), ","); got != "update_check" {
		t.Fatalf("read-only tools = %s", got)
	}
	tools := Tools(service, true)
	if got := strings.Join(toolNames(tools), ","); got != "update_check,update_apply,update_rollback" {
		t.Fatalf("tools = %s", got)
	}
	for _, tool := range tools {
		if tool.Spec.Write != (tool.Spec.Name != "update_check") {
			t.Fatalf("%s write = %v", tool.Spec.Name, tool.Spec.Write)
		}
		if len(tool.Spec.Description) > 260 {
			t.Fatalf("%s description is %d bytes", tool.Spec.Name, len(tool.Spec.Description))
		}
	}
	for _, tool := range tools[1:] {
		for _, phrase := range []string{"restarts or reconnects", "test call", "update_rollback"} {
			if !strings.Contains(tool.Spec.Description, phrase) {
				t.Fatalf("%s description lacks %q: %s", tool.Spec.Name, phrase, tool.Spec.Description)
			}
		}
	}
}

func TestToolsRegisterOnServer(t *testing.T) {
	server := mcpserver.New(mcpserver.Options{Name: "test"})
	for _, tool := range Tools(&fakeService{}, true) {
		tool.Add(server)
	}
	specs := server.Tools()
	if len(specs) != 3 || specs[0].Name != "update_check" || specs[0].Write || !specs[1].Write || specs[1].Source != "tms update" {
		t.Fatalf("specs = %+v", specs)
	}
}

func TestToolErrorsReachTheModel(t *testing.T) {
	service := &fakeService{err: &ManagedInstallError{Method: InstallMise, Command: "mise upgrade github:eduvhc/connectors"}}
	_, err := handler(service.Apply)(context.Background(), noInput{})
	var fault mcpserver.Fault
	if !errors.As(err, &fault) || !strings.Contains(fault.Message, "mise upgrade github:eduvhc/connectors") {
		t.Fatalf("error = %v", err)
	}
	service = &fakeService{apply: Result{Updated: true, RestartRequired: true}}
	result, err := handler(service.Apply)(context.Background(), noInput{})
	if err != nil || !result.Updated || !result.RestartRequired {
		t.Fatalf("result = %+v, %v", result, err)
	}
}
