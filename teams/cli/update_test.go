package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/eduvhc/connectors/kit/update"
	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
)

type fakeUpdateService struct {
	cfg        update.Config
	check      update.Result
	apply      update.Result
	rollback   update.Result
	calls      []string
	configured update.Config
}

func (f *fakeUpdateService) Config() update.Config { return f.cfg }

func (f *fakeUpdateService) Check(context.Context) (update.Result, error) {
	f.calls = append(f.calls, "check")
	return f.check, nil
}

func (f *fakeUpdateService) Apply(context.Context) (update.Result, error) {
	f.calls = append(f.calls, "apply")
	return f.apply, nil
}

func (f *fakeUpdateService) Rollback(context.Context) (update.Result, error) {
	f.calls = append(f.calls, "rollback")
	return f.rollback, nil
}

type updateHarness struct {
	app         *App
	out         bytes.Buffer
	err         bytes.Buffer
	service     *fakeUpdateService
	clientCalls int
	storeCalls  int
}

func newUpdateHarness(service *fakeUpdateService) *updateHarness {
	harness := &updateHarness{service: service}
	service.cfg = UpdateConfig("0.6.0")
	harness.app = NewApp("0.6.0", &harness.out, &harness.err)
	harness.app.updater = func(cfg update.Config) update.Service {
		service.configured = cfg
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

func TestUpdateConfigNamesTheTeamsRelease(t *testing.T) {
	cfg := UpdateConfig("0.6.0")
	if cfg.Repo != "eduvhc/connectors" || cfg.TagPrefix != "teams/v" || cfg.Binary != "tms" || cfg.Version != "0.6.0" {
		t.Fatalf("config = %+v", cfg)
	}
}

func TestUpdateCommandRoutesToTheSharedPackage(t *testing.T) {
	service := &fakeUpdateService{
		check:    update.Result{CurrentVersion: "0.6.0", LatestVersion: "0.7.0", UpdateAvailable: true, InstallMethod: update.InstallDirect},
		apply:    update.Result{CurrentVersion: "0.6.0", LatestVersion: "0.7.0", UpdateAvailable: true, Updated: true, InstallMethod: update.InstallDirect},
		rollback: update.Result{CurrentVersion: "0.7.0", RestoredVersion: "0.6.0", RolledBack: true, InstallMethod: update.InstallDirect},
	}
	harness := newUpdateHarness(service)
	if code := harness.run("update", "--check"); code != 0 || !strings.Contains(harness.out.String(), "Run 'tms update' to install it.") {
		t.Fatalf("check = %d %q %q", code, harness.out.String(), harness.err.String())
	}
	if code := harness.run("update"); code != 0 || !strings.Contains(harness.out.String(), "Updated tms 0.6.0 -> 0.7.0.") {
		t.Fatalf("apply = %d %q", code, harness.out.String())
	}
	if code := harness.run("update", "--rollback", "--json"); code != 0 || !strings.Contains(harness.out.String(), `"rolledBack": true`) {
		t.Fatalf("rollback = %d %q", code, harness.out.String())
	}
	if got := strings.Join(service.calls, ","); got != "check,apply,rollback" {
		t.Fatalf("calls = %s", got)
	}
	if harness.clientCalls != 0 || harness.storeCalls != 0 || service.configured.Version != "0.6.0" {
		t.Fatalf("update must not touch Teams: client=%d store=%d cfg=%+v", harness.clientCalls, harness.storeCalls, service.configured)
	}
	if code := harness.run("help"); code != 0 || !strings.Contains(harness.out.String(), "update") {
		t.Fatalf("help = %d %q", code, harness.out.String())
	}
}
