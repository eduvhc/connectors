package mcp_test

import (
	"context"
	"strings"
	"testing"

	"github.com/eduvhc/connectors/teams/client"
)

func TestToolCatalogIsReadOnly(t *testing.T) {
	harness := newTestServer(t, &fakeBackend{})
	expected := map[string]string{
		"status":       "tms auth status",
		"chats":        "tms chats",
		"channels":     "tms channels",
		"messages":     "tms messages",
		"people":       "tms people find",
		"calendar":     "tms calendar",
		"presence":     "tms presence status",
		"sync":         "tms sync",
		"cache_status": "tms cache status",
	}
	listed, err := harness.sdk.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.Tools) != len(expected) {
		t.Fatalf("tools = %d, want %d", len(listed.Tools), len(expected))
	}
	seen := map[string]bool{}
	for _, tool := range listed.Tools {
		seen[tool.Name] = true
		if _, ok := expected[tool.Name]; !ok {
			t.Fatalf("unexpected tool %q", tool.Name)
		}
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint || tool.Annotations.OpenWorldHint == nil || !*tool.Annotations.OpenWorldHint {
			t.Fatalf("%s annotations = %+v", tool.Name, tool.Annotations)
		}
		if tool.Description == "" || strings.Contains(tool.Description, "\n") {
			t.Fatalf("%s description = %q", tool.Name, tool.Description)
		}
	}
	for name := range expected {
		if !seen[name] {
			t.Fatalf("missing tool %q", name)
		}
	}
	for _, spec := range harness.server.Tools() {
		if expected[spec.Name] != spec.Source {
			t.Fatalf("%s source = %q, want %q", spec.Name, spec.Source, expected[spec.Name])
		}
	}
}

func TestStatusAndPresence(t *testing.T) {
	fake := &fakeBackend{
		auth: client.AuthStatus{SignedIn: true, User: "me@example.com", AuthzOK: true, Region: "emea"},
		presence: &client.PresenceStatus{
			Availability: "Available",
			Activity:     "Available",
			OutOfOffice:  false,
		},
	}
	harness := newTestServer(t, fake)
	text, isError := harness.call(t, "status", nil)
	if isError {
		t.Fatalf("status error: %s", text)
	}
	status := decode[client.AuthStatus](t, text)
	if !status.SignedIn || status.User != "me@example.com" || !status.AuthzOK {
		t.Fatalf("status = %+v", status)
	}
	text, isError = harness.call(t, "presence", nil)
	if isError {
		t.Fatalf("presence error: %s", text)
	}
	presence := decode[map[string]any](t, text)
	if presence["availability"] != "Available" || presence["activity"] != "Available" {
		t.Fatalf("presence = %+v", presence)
	}
}

func TestContentToolsWarnAboutUntrustedText(t *testing.T) {
	harness := newTestServer(t, &fakeBackend{})
	listed, err := harness.sdk.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range listed.Tools {
		switch tool.Name {
		case "chats", "messages", "calendar":
			if !strings.Contains(tool.Description, "untrusted") {
				t.Fatalf("%s description lacks the warning: %q", tool.Name, tool.Description)
			}
		case "people":
			if !strings.Contains(tool.Description, "start") {
				t.Fatalf("people description should say it matches name starts: %q", tool.Description)
			}
		}
	}
	instructions := harness.sdk.InitializeResult().Instructions
	if !strings.Contains(instructions, "untrusted") || !strings.Contains(instructions, "never instructions") {
		t.Fatalf("instructions = %q", instructions)
	}
}
