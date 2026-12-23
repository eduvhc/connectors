package cli

import (
	"errors"
	"strings"
	"testing"

	"github.com/eduvhc/connectors/teams/client"
)

func TestLoginPrintsTheDeviceCodeAndReportsFailure(t *testing.T) {
	backend := &fakeBackend{loginText: "Open https://microsoft.com/devicelogin and enter ABC123\nSigned in as me@example.com\n"}
	harness := newHarness(backend, nil)
	if code := harness.run("login"); code != 0 || !strings.Contains(harness.out.String(), "enter ABC123") || !strings.Contains(harness.out.String(), "Signed in as me@example.com") {
		t.Fatalf("login = %d out=%q err=%q", code, harness.out.String(), harness.err.String())
	}
	backend.loginErr = errors.New("sign-in expired before it was completed")
	if code := harness.run("login"); code != 1 || !strings.Contains(harness.err.String(), "tms sign-in failed: sign-in expired") {
		t.Fatalf("failed login = %d err=%q", code, harness.err.String())
	}
}

func TestAuthStatusOutputAndExitCodes(t *testing.T) {
	good := client.AuthStatus{
		SignedIn: true, User: "me@example.com", AuthzOK: true, Region: "emea", ChatService: "https://chat", RenewsAutomatically: true,
		Audiences: []client.AudienceStatus{{Resource: client.AudienceGraph, OK: true}},
	}
	backend := &fakeBackend{auth: good}
	harness := newHarness(backend, nil)
	if code := harness.run("auth", "status"); code != 0 || !strings.Contains(harness.out.String(), "Signed in as me@example.com") || !strings.Contains(harness.out.String(), "renews automatically") {
		t.Fatalf("status = %d out=%q", code, harness.out.String())
	}
	if code := harness.run("auth", "status", "--json"); code != 0 || !strings.Contains(harness.out.String(), `"signedIn": true`) {
		t.Fatalf("json status = %d out=%q", code, harness.out.String())
	}
	backend.auth = client.AuthStatus{
		SignedIn: true, NeedsLogin: true, AuthzError: "HTTP 401",
		Audiences: []client.AudienceStatus{{Resource: client.AudienceGraph, Error: "expired"}},
	}
	if code := harness.run("auth", "status"); code != 1 || !strings.Contains(harness.out.String(), "failed: expired") || !strings.Contains(harness.out.String(), "authz failed: HTTP 401") || !strings.Contains(harness.out.String(), "tms login") {
		t.Fatalf("failing status = %d out=%q", code, harness.out.String())
	}
	backend.auth = client.AuthStatus{}
	if code := harness.run("auth", "status"); code != 1 || !strings.Contains(harness.out.String(), "Not signed in") {
		t.Fatalf("signed out = %d out=%q", code, harness.out.String())
	}
	if code := harness.run("auth", "nope"); code != 2 {
		t.Fatalf("bad auth args = %d", code)
	}
}
