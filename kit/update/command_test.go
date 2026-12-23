package update

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type fakeService struct {
	check, apply, rollback Result
	err                    error
	calls                  []string
}

func (f *fakeService) Config() Config { return testConfig() }

func (f *fakeService) Check(context.Context) (Result, error) {
	f.calls = append(f.calls, "check")
	return f.check, f.err
}

func (f *fakeService) Apply(context.Context) (Result, error) {
	f.calls = append(f.calls, "apply")
	return f.apply, f.err
}

func (f *fakeService) Rollback(context.Context) (Result, error) {
	f.calls = append(f.calls, "rollback")
	return f.rollback, f.err
}

func runCommand(service Service, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := Command(service)(context.Background(), args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestCommandDispatch(t *testing.T) {
	service := &fakeService{
		check:    Result{CurrentVersion: "0.6.0", LatestVersion: "0.7.0", UpdateAvailable: true, InstallMethod: InstallDirect},
		apply:    Result{CurrentVersion: "0.6.0", LatestVersion: "0.7.0", UpdateAvailable: true, Updated: true, InstallMethod: InstallDirect},
		rollback: Result{CurrentVersion: "0.7.0", RestoredVersion: "0.6.0", RolledBack: true, InstallMethod: InstallDirect},
	}
	code, out, _ := runCommand(service, "--check", "--json")
	var result Result
	if code != 0 || json.Unmarshal([]byte(out), &result) != nil || !result.UpdateAvailable || result.Updated {
		t.Fatalf("check = %d %q", code, out)
	}
	if code, out, _ = runCommand(service); code != 0 || !strings.HasPrefix(out, "Updated tms 0.6.0 -> 0.7.0.\n") || !strings.Contains(out, "tms update --rollback") {
		t.Fatalf("apply = %d %q", code, out)
	}
	if code, out, _ = runCommand(service, "--rollback"); code != 0 || !strings.HasPrefix(out, "Rolled back tms 0.7.0 -> 0.6.0.\n") {
		t.Fatalf("rollback = %d %q", code, out)
	}
	if got := strings.Join(service.calls, ","); got != "check,apply,rollback" {
		t.Fatalf("calls = %s", got)
	}
}

func TestCommandHumanOutputs(t *testing.T) {
	cases := map[string]Result{
		"Update available: 0.6.0 -> 0.7.0. Run 'tms update' to install it.":            {CurrentVersion: "0.6.0", LatestVersion: "0.7.0", UpdateAvailable: true},
		"Update available: 0.6.0 -> 0.7.0. Run: mise upgrade github:eduvhc/connectors": {CurrentVersion: "0.6.0", LatestVersion: "0.7.0", UpdateAvailable: true, UpdateCommand: "mise upgrade github:eduvhc/connectors"},
		"Development build; latest release is 0.7.0. Install a release to update.":     {CurrentVersion: "dev", LatestVersion: "0.7.0", UpdateAvailable: true, DevBuild: true},
		"Already up to date (0.7.0).": {CurrentVersion: "0.7.0", LatestVersion: "0.7.0"},
	}
	for want, result := range cases {
		code, out, _ := runCommand(&fakeService{check: result}, "--check")
		if code != 0 || strings.TrimSpace(out) != want {
			t.Fatalf("output = %d %q, want %q", code, out, want)
		}
	}
}

func TestCommandErrorsAndUsage(t *testing.T) {
	if code, _, errOut := runCommand(&fakeService{err: errors.New("network down")}, "--check"); code != 1 || !strings.Contains(errOut, "tms update failed: network down") {
		t.Fatalf("failure = %d %q", code, errOut)
	}
	managed := &ManagedInstallError{Method: InstallMise, Command: "mise upgrade github:eduvhc/connectors"}
	if code, _, errOut := runCommand(&fakeService{err: managed}); code != 1 || !strings.Contains(errOut, "mise upgrade github:eduvhc/connectors") {
		t.Fatalf("managed = %d %q", code, errOut)
	}
	service := &fakeService{apply: Result{CurrentVersion: "0.6.0", InstallMethod: InstallMise, UpdateCommand: managed.Command}, err: managed}
	code, out, errOut := runCommand(service, "--json")
	var result Result
	if code != 1 || errOut != "" || json.Unmarshal([]byte(out), &result) != nil || result.InstallMethod != InstallMise || result.UpdateCommand != managed.Command {
		t.Fatalf("managed json = %d %q %q", code, out, errOut)
	}
	for _, args := range [][]string{{"extra"}, {"--check", "--rollback"}} {
		if code, _, errOut := runCommand(&fakeService{}, args...); code != 2 || !strings.Contains(errOut, "usage: tms update [--check | --rollback] [--json]") {
			t.Fatalf("usage %v = %d %q", args, code, errOut)
		}
	}
	if code, _, _ := runCommand(&fakeService{}, "--nope"); code != 2 {
		t.Fatalf("unknown flag = %d", code)
	}
}
