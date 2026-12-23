package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
)

func TestCacheStatusErrorPaths(t *testing.T) {
	store := &cliStore{statusErr: errors.New("db locked")}
	harness := newHarness(&fakeBackend{}, store)
	if code := harness.run("cache", "status"); code != 1 || !strings.Contains(harness.err.String(), "db locked") {
		t.Fatalf("status error = %d err=%q", code, harness.err.String())
	}
	harness.app.openReadStore = func(client.Config) (app.Store, error) { return nil, errors.New("schema too new") }
	if code := harness.run("cache", "status"); code != 1 || !strings.Contains(harness.err.String(), "schema too new") {
		t.Fatalf("open error = %d err=%q", code, harness.err.String())
	}
	harness.app.openReadStore = func(client.Config) (app.Store, error) { return nil, app.ErrCacheNotFound }
	if code := harness.run("cache", "status", "--json"); code != 0 || !strings.Contains(harness.out.String(), `"messages": 0`) {
		t.Fatalf("missing cache = %d out=%q", code, harness.out.String())
	}
	if code := harness.run("cache", "status", "extra"); code != 2 {
		t.Fatalf("status positional = %d", code)
	}
}

func TestCacheClearErrorPaths(t *testing.T) {
	store := &cliStore{clearErr: errors.New("disk full")}
	harness := newHarness(&fakeBackend{}, store)
	if code := harness.run("cache", "clear"); code != 1 || !strings.Contains(harness.err.String(), "disk full") {
		t.Fatalf("clear error = %d err=%q", code, harness.err.String())
	}
	store.clearErr = fmt.Errorf("%w: no space", app.ErrNotCompacted)
	if code := harness.run("cache", "clear"); code != 0 || !strings.Contains(harness.err.String(), "warning") || !strings.Contains(harness.out.String(), "Cache cleared.") {
		t.Fatalf("compaction warning = %d out=%q err=%q", code, harness.out.String(), harness.err.String())
	}
	store.clearErr = nil
	if code := harness.run("cache", "clear", "--conversation", "19:a@thread.v2"); code != 0 || !strings.Contains(harness.out.String(), "Cleared cache for 19:a@thread.v2.") {
		t.Fatalf("conversation clear = %d out=%q", code, harness.out.String())
	}
	harness.app.openStore = func(client.Config) (app.Store, error) { return nil, errors.New("cannot open") }
	if code := harness.run("cache", "clear"); code != 1 || !strings.Contains(harness.err.String(), "cannot open") {
		t.Fatalf("open failure = %d err=%q", code, harness.err.String())
	}
}

func TestCachePrune(t *testing.T) {
	t.Setenv(app.RetentionEnv, "")
	store := &cliStore{pruneReport: app.PruneReport{Messages: 3, Conversations: 1, People: 2}}
	harness := newHarness(&fakeBackend{}, store)
	if code := harness.run("cache", "prune"); code != 0 || !strings.Contains(harness.out.String(), "Pruned 3 messages, 1 conversations, 2 people.") {
		t.Fatalf("prune = %d out=%q err=%q", code, harness.out.String(), harness.err.String())
	}
	if age := time.Since(store.pruneBefore); age < 89*24*time.Hour || age > 91*24*time.Hour {
		t.Fatalf("default retention cut %v ago", age)
	}
	if code := harness.run("cache", "prune", "--days", "7", "--json"); code != 0 || !strings.Contains(harness.out.String(), `"messages": 3`) {
		t.Fatalf("prune json = %d out=%q", code, harness.out.String())
	}
	if age := time.Since(store.pruneBefore); age < 6*24*time.Hour || age > 8*24*time.Hour {
		t.Fatalf("--days 7 cut %v ago", age)
	}
	if code := harness.run("cache", "prune", "--days", "0"); code != 2 || !strings.Contains(harness.err.String(), "cache clear") {
		t.Fatalf("zero days = %d err=%q", code, harness.err.String())
	}
	if code := harness.run("cache", "prune", "extra"); code != 2 {
		t.Fatalf("positional = %d", code)
	}
	store.pruneErr = fmt.Errorf("%w: busy", app.ErrNotCompacted)
	if code := harness.run("cache", "prune"); code != 0 || !strings.Contains(harness.err.String(), "warning") {
		t.Fatalf("compaction warning = %d err=%q", code, harness.err.String())
	}
	store.pruneErr = errors.New("locked")
	if code := harness.run("cache", "prune"); code != 1 {
		t.Fatalf("prune error = %d", code)
	}
	t.Setenv(app.RetentionEnv, "soon")
	if code := harness.run("cache", "prune"); code != 1 || !strings.Contains(harness.err.String(), app.RetentionEnv) {
		t.Fatalf("bad retention = %d err=%q", code, harness.err.String())
	}
}

func TestSyncRejectsABadRetentionSetting(t *testing.T) {
	t.Setenv(app.RetentionEnv, "-3")
	harness := newHarness(&fakeBackend{}, &cliStore{})
	if code := harness.run("sync"); code != 1 || !strings.Contains(harness.err.String(), app.RetentionEnv) {
		t.Fatalf("sync = %d err=%q", code, harness.err.String())
	}
}

func TestMCPRefusesAnUnusableDataDirectory(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMS_DATA_DIR", filepath.Join(blocker, "state"))
	harness := newHarness(&fakeBackend{}, nil)
	if code := harness.run("mcp"); code != 1 || !strings.Contains(harness.err.String(), "TMS_DATA_DIR") {
		t.Fatalf("mcp = %d err=%q", code, harness.err.String())
	}
}
