package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/eduvhc/connectors/google/client"
	"github.com/eduvhc/connectors/kit/command"
)

func TestToolListIsSmallAndHasNoPermanentDelete(t *testing.T) {
	_, session := newHarness(t, nil)
	listed, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(listed.Tools)
	if len(encoded) > 12000 {
		t.Fatalf("tools/list is %d chars, over the 12000 budget", len(encoded))
	}
	readOnly := map[string]bool{"mail_search": true, "mail_read": true, "calendar_events": true, "drive_search": true, "drive_read": true, "tasks_list": true}
	if len(listed.Tools) != 12 {
		t.Fatalf("tools = %d", len(listed.Tools))
	}
	for _, tool := range listed.Tools {
		if strings.Contains(tool.Name, "delete") {
			t.Fatalf("tool %s deletes", tool.Name)
		}
		if tool.Annotations.ReadOnlyHint != readOnly[tool.Name] {
			t.Fatalf("%s readOnly = %v", tool.Name, tool.Annotations.ReadOnlyHint)
		}
	}
}

func TestSignInErrorReachesTheModel(t *testing.T) {
	gwsClient := client.New("/usr/local/bin/gws", nil)
	gwsClient.Runner = runnerFunc(func(context.Context, command.Command) ([]byte, error) {
		return nil, &command.Error{ExitCode: 1, Stderr: "Using keyring backend: keyring\nerror[auth]: Authentication failed"}
	})
	err := gwsClient.Do(context.Background(), client.Call{Service: "gmail", Resource: "users", Method: "x"}, nil)
	if ErrorText(err) != client.ErrSignIn.Error() {
		t.Fatalf("error = %v", err)
	}
}
