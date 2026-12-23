package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
	"github.com/eduvhc/connectors/teams/internal/update"
)

type fakeUpdateService struct {
	checkResult  update.Result
	checkErr     error
	updateResult update.Result
	updateErr    error
	checkCalls   int
	updateCalls  int
}

func (f *fakeUpdateService) Check(context.Context) (update.Result, error) {
	f.checkCalls++
	return f.checkResult, f.checkErr
}

func (f *fakeUpdateService) Update(context.Context) (update.Result, error) {
	f.updateCalls++
	return f.updateResult, f.updateErr
}

type updateHarness struct {
	app            *App
	out            bytes.Buffer
	err            bytes.Buffer
	service        *fakeUpdateService
	clientCalls    int
	storeCalls     int
	factoryVersion string
}

func newUpdateHarness(service *fakeUpdateService) *updateHarness {
	harness := &updateHarness{service: service}
	harness.app = NewApp("0.6.0", &harness.out, &harness.err)
	harness.app.updater = func(version string) UpdateService {
		harness.factoryVersion = version
		return service
	}
	harness.app.client = func(client.Config) Backend {
		harness.clientCalls++
		return &fakeBackend{}
	}
	harness.app.openStore = func(client.Config) (app.Store, error) {
		harness.storeCalls++
		return nil, errors.New("unexpected cache access")
	}
	harness.app.openReadStore = harness.app.openStore
	return harness
}

func (h *updateHarness) run(args ...string) int {
	h.out.Reset()
	h.err.Reset()
	return h.app.Run(context.Background(), args)
}

func TestUpdateCommandCheckJSON(t *testing.T) {
	service := &fakeUpdateService{checkResult: update.Result{
		CurrentVersion:  "0.6.0",
		LatestVersion:   "0.7.0",
		UpdateAvailable: true,
		ReleaseURL:      "https://github.com/eduvhc/connectors/releases/tag/teams/v0.7.0",
		InstallMethod:   "direct",
	}}
	harness := newUpdateHarness(service)
	if code := harness.run("update", "--check", "--json"); code != 0 {
		t.Fatalf("update check failed: %d %s", code, harness.err.String())
	}
	var result update.Result
	if err := json.Unmarshal(harness.out.Bytes(), &result); err != nil {
		t.Fatalf("update json: %v %s", err, harness.out.String())
	}
	if result.CurrentVersion != "0.6.0" || result.LatestVersion != "0.7.0" || !result.UpdateAvailable || result.Updated || result.InstallMethod != "direct" {
		t.Fatalf("result = %+v", result)
	}
	if service.checkCalls != 1 || service.updateCalls != 0 || harness.factoryVersion != "0.6.0" || harness.clientCalls != 0 || harness.storeCalls != 0 {
		t.Fatalf("calls check=%d update=%d version=%q client=%d store=%d", service.checkCalls, service.updateCalls, harness.factoryVersion, harness.clientCalls, harness.storeCalls)
	}
}

func TestUpdateCommandApplyJSON(t *testing.T) {
	service := &fakeUpdateService{updateResult: update.Result{
		CurrentVersion:  "0.6.0",
		LatestVersion:   "0.7.0",
		UpdateAvailable: true,
		Updated:         true,
		InstallMethod:   "direct",
	}}
	harness := newUpdateHarness(service)
	if code := harness.run("update", "--json"); code != 0 {
		t.Fatalf("update failed: %d %s", code, harness.err.String())
	}
	var result update.Result
	if err := json.Unmarshal(harness.out.Bytes(), &result); err != nil {
		t.Fatalf("update json: %v %s", err, harness.out.String())
	}
	if !result.Updated || service.updateCalls != 1 || service.checkCalls != 0 {
		t.Fatalf("result=%+v calls check=%d update=%d", result, service.checkCalls, service.updateCalls)
	}
}

func TestUpdateCommandHumanOutputs(t *testing.T) {
	updated := &fakeUpdateService{updateResult: update.Result{CurrentVersion: "0.6.0", LatestVersion: "0.7.0", UpdateAvailable: true, Updated: true, InstallMethod: "direct"}}
	harness := newUpdateHarness(updated)
	if code := harness.run("update"); code != 0 || strings.TrimSpace(harness.out.String()) != "Updated tms 0.6.0 -> 0.7.0." {
		t.Fatalf("updated output = %d %q %q", code, harness.out.String(), harness.err.String())
	}

	available := &fakeUpdateService{checkResult: update.Result{CurrentVersion: "0.6.0", LatestVersion: "0.7.0", UpdateAvailable: true, InstallMethod: "direct"}}
	harness = newUpdateHarness(available)
	if code := harness.run("update", "--check"); code != 0 || strings.TrimSpace(harness.out.String()) != "Update available: 0.6.0 -> 0.7.0. Run 'tms update' to install it." {
		t.Fatalf("available output = %d %q", code, harness.out.String())
	}

	homebrew := &fakeUpdateService{checkResult: update.Result{CurrentVersion: "0.6.0", LatestVersion: "0.7.0", UpdateAvailable: true, InstallMethod: update.InstallHomebrew, UpdateCommand: update.HomebrewUpgradeCommand}}
	harness = newUpdateHarness(homebrew)
	if code := harness.run("update", "--check"); code != 0 || !strings.Contains(harness.out.String(), "brew upgrade --cask eduvhc/tap/tms") {
		t.Fatalf("homebrew output = %d %q", code, harness.out.String())
	}

	dev := &fakeUpdateService{checkResult: update.Result{CurrentVersion: "dev", LatestVersion: "0.7.0", UpdateAvailable: true, InstallMethod: update.InstallDirect, DevBuild: true}}
	harness = newUpdateHarness(dev)
	if code := harness.run("update", "--check"); code != 0 || strings.TrimSpace(harness.out.String()) != "Development build; latest release is 0.7.0. Install a release to update." {
		t.Fatalf("dev output = %d %q", code, harness.out.String())
	}

	current := &fakeUpdateService{updateResult: update.Result{CurrentVersion: "0.7.0", LatestVersion: "0.7.0", InstallMethod: "direct"}}
	harness = newUpdateHarness(current)
	if code := harness.run("update"); code != 0 || strings.TrimSpace(harness.out.String()) != "Already up to date (0.7.0)." {
		t.Fatalf("current output = %d %q", code, harness.out.String())
	}
}

func TestUpdateCommandErrorsAndUsage(t *testing.T) {
	checkFailure := &fakeUpdateService{checkErr: errors.New("network down")}
	harness := newUpdateHarness(checkFailure)
	if code := harness.run("update", "--check"); code != 1 || !strings.Contains(harness.err.String(), "tms update failed: network down") {
		t.Fatalf("check failure = %d %q", code, harness.err.String())
	}

	updateFailure := &fakeUpdateService{updateErr: &update.ManagedInstallError{Method: update.InstallHomebrew, Command: update.HomebrewUpgradeCommand}}
	harness = newUpdateHarness(updateFailure)
	if code := harness.run("update"); code != 1 || !strings.Contains(harness.err.String(), "brew upgrade --cask eduvhc/tap/tms") {
		t.Fatalf("update failure = %d %q", code, harness.err.String())
	}

	managedFailure := &fakeUpdateService{
		updateResult: update.Result{CurrentVersion: "0.6.0", InstallMethod: update.InstallHomebrew, UpdateCommand: update.HomebrewUpgradeCommand},
		updateErr:    &update.ManagedInstallError{Method: update.InstallHomebrew, Command: update.HomebrewUpgradeCommand},
	}
	harness = newUpdateHarness(managedFailure)
	if code := harness.run("update", "--json"); code != 1 {
		t.Fatalf("managed json update = %d", code)
	}
	var managedResult update.Result
	if err := json.Unmarshal(harness.out.Bytes(), &managedResult); err != nil {
		t.Fatalf("managed json output: %v %q", err, harness.out.String())
	}
	if managedResult.CurrentVersion != "0.6.0" || managedResult.InstallMethod != update.InstallHomebrew || managedResult.UpdateCommand != update.HomebrewUpgradeCommand {
		t.Fatalf("managed result = %+v", managedResult)
	}
	if harness.err.Len() != 0 {
		t.Fatalf("managed json wrote stderr: %q", harness.err.String())
	}

	harness = newUpdateHarness(&fakeUpdateService{})
	if code := harness.run("update", "extra"); code != 2 || !strings.Contains(harness.err.String(), "usage: tms update [--check] [--json]") {
		t.Fatalf("positional args = %d %q", code, harness.err.String())
	}
	if code := harness.run("update", "--nope"); code != 2 {
		t.Fatalf("unknown flag = %d", code)
	}
	if code := harness.run("help"); code != 0 || !strings.Contains(harness.out.String(), "update") {
		t.Fatalf("help output = %d %q", code, harness.out.String())
	}
}
