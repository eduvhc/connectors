package keepalive

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eduvhc/connectors/teams/client"
)

func newSource(t *testing.T) (*Source, *Store) {
	t.Helper()
	store := NewStore(t.TempDir())
	events := NewEvents(store.EventsPath(), slog.New(slog.NewJSONHandler(io.Discard, nil)))
	return NewSource(testSchedule(t, "0"), store, events), store
}

func TestSourceUsesTheDefaultsUntilAnOverrideIsSet(t *testing.T) {
	source, _ := newSource(t)
	now := at("2026-12-23", 8, 45)
	if source.Current(now).Inside(now) {
		t.Fatal("08:45 is before the default 09:00")
	}
	view := source.Describe(now)
	if view.Source != "default" || view.Active.From != "09:00" || view.Working {
		t.Fatalf("default view: %+v", view)
	}
	if _, err := source.Set(Request{From: "0830", Until: "1830", SlackMinutes: intp(0)}, now); err != nil {
		t.Fatal(err)
	}
	if !source.Current(now).Inside(now) {
		t.Fatal("the override must apply at once")
	}
	view = source.Describe(now)
	if view.Source != "override" || view.Active.From != "08:30" || view.Default.From != "09:00" || view.Today != "08:30 to 18:30" || !view.Working {
		t.Fatalf("override view: %+v", view)
	}
}

func TestSourceWritesAPrivateFileAndRecordsTheChange(t *testing.T) {
	source, store := newSource(t)
	now := at("2026-12-23", 10, 0)
	if _, err := source.Set(Request{SlackMinutes: intp(15)}, now); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(store.dir, overrideFile))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("override file: %v %v", info, err)
	}
	lines := strings.Join(Tail(store.EventsPath(), 0), "\n")
	if !strings.Contains(lines, EventScheduleChanged) || !strings.Contains(lines, "15 minutes") {
		t.Fatalf("events: %s", lines)
	}
}

func TestSourceRejectsABadRequestWithoutTouchingTheFile(t *testing.T) {
	source, store := newSource(t)
	if _, err := source.Set(Request{From: "1900", Until: "0800"}, at("2026-12-23", 10, 0)); err == nil {
		t.Fatal("expected an error")
	}
	if _, err := os.Stat(filepath.Join(store.dir, overrideFile)); !os.IsNotExist(err) {
		t.Fatal("a rejected request must not write")
	}
}

func TestSourceResetReturnsToTheDefaults(t *testing.T) {
	source, store := newSource(t)
	now := at("2026-12-23", 10, 0)
	source.Set(Request{From: "0700"}, now)
	view, err := source.Reset(now)
	if err != nil || view.Source != "default" || view.Active.From != "09:00" {
		t.Fatalf("reset: %+v %v", view, err)
	}
	if _, err := source.Reset(now); err != nil {
		t.Fatalf("resetting twice must be fine: %v", err)
	}
	if !strings.Contains(strings.Join(Tail(store.EventsPath(), 0), "\n"), EventScheduleReset) {
		t.Fatal("reset was not recorded")
	}
}

func TestSourceExpiresAnOverrideAfterItsLastDay(t *testing.T) {
	source, _ := newSource(t)
	source.Set(Request{From: "0700", Through: "2026-12-24"}, at("2026-12-23", 10, 0))
	if got := source.Current(at("2026-12-24", 7, 30)); got.From != 420 {
		t.Fatalf("the last day still uses the override: %+v", got.Info())
	}
	if got := source.Current(at("2026-12-25", 7, 30)); got.From != 540 {
		t.Fatalf("the day after falls back to the defaults: %+v", got.Info())
	}
}

func TestSourceIgnoresACorruptFile(t *testing.T) {
	source, store := newSource(t)
	os.WriteFile(filepath.Join(store.dir, overrideFile), []byte("{not json"), 0o600)
	if got := source.Current(at("2026-12-23", 10, 0)); got.From != 540 {
		t.Fatalf("a corrupt file must fall back to the defaults: %+v", got.Info())
	}
	os.WriteFile(filepath.Join(store.dir, overrideFile), []byte(`{"days":[1],"from":"2300","until":"2310","slackMinutes":0}`), 0o600)
	if got := source.Current(at("2026-12-23", 10, 0)); got.From != 540 {
		t.Fatal("an invalid override must fall back to the defaults")
	}
}

func TestPolicyFollowsTheScheduleChangedWhileRunning(t *testing.T) {
	source, _ := newSource(t)
	state := &State{}
	policy := &Policy{Schedule: source, State: state, Events: source.Events}
	now := at("2026-12-23", 8, 45)
	action, _ := policy.Decide(context.Background(), available(), now)
	if action.Heartbeat.Availability != client.PresenceAway {
		t.Fatalf("before the default start: %+v", action.Heartbeat)
	}
	source.Set(Request{From: "0830"}, now)
	action, _ = policy.Decide(context.Background(), available(), now.Add(30*time.Second))
	if action.Heartbeat.Availability != client.PresenceAvailable {
		t.Fatalf("after moving the start earlier: %+v", action.Heartbeat)
	}
}

func TestSourceSaysOnceWhyItIgnoresAFile(t *testing.T) {
	source, store := newSource(t)
	os.WriteFile(filepath.Join(store.dir, overrideFile), []byte("{not json"), 0o600)
	now := at("2026-12-23", 10, 0)
	source.Current(now)
	source.Current(now)
	lines := strings.Join(Tail(store.EventsPath(), 0), "\n")
	if strings.Count(lines, EventScheduleIgnored) != 1 {
		t.Fatalf("expected one schedule.ignored event, got:\n%s", lines)
	}
}

func TestSourceReadsTheFirstReleasesFile(t *testing.T) {
	source, store := newSource(t)
	os.WriteFile(filepath.Join(store.dir, overrideFile), []byte(`{"days":[1,2,3,4,5],"from":"0830","until":"1800","slackMinutes":5,"setAt":"x"}`), 0o600)
	if got := source.Current(at("2026-12-23", 10, 0)); got.From != 510 || got.Until != 1080 || got.Slack != 5 {
		t.Fatalf("%+v", got.Info())
	}
}

func TestSourceKeepsEveryConcurrentChange(t *testing.T) {
	source, _ := newSource(t)
	now := at("2026-12-23", 10, 0)
	var wg sync.WaitGroup
	for _, request := range []Request{{From: "08:30"}, {Until: "18:00"}, {SlackMinutes: intp(7)}} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := source.Set(request, now); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if got := source.Current(now); got.From != 510 || got.Until != 1080 || got.Slack != 7 {
		t.Fatalf("an update was lost: %+v", got.Info())
	}
}

func TestSourceKeepsTheThroughAcrossLaterChanges(t *testing.T) {
	source, _ := newSource(t)
	now := at("2026-12-23", 10, 0)
	if _, err := source.Set(Request{From: "0800", Through: "2026-12-30"}, now); err != nil {
		t.Fatal(err)
	}
	view, err := source.Set(Request{Until: "1900"}, now)
	if err != nil || view.Through != "2026-12-30" {
		t.Fatalf("through lost: %+v %v", view, err)
	}
	view, err = source.Set(Request{Through: "none"}, now)
	if err != nil || view.Through != "" || view.Source != "override" {
		t.Fatalf("cleared: %+v %v", view, err)
	}
	if view = source.Describe(at("2027-02-01", 10, 0)); view.Source != "override" {
		t.Fatalf("a cleared override stays: %+v", view)
	}
}

func TestSourceCachesTheOverrideUntilTheFileChanges(t *testing.T) {
	source, _ := newSource(t)
	now := at("2026-12-23", 10, 0)
	if _, err := source.Set(Request{From: "0800"}, now); err != nil {
		t.Fatal(err)
	}
	if source.Current(now).From != 480 {
		t.Fatal("override not read")
	}
	path := source.overridePath()
	info, _ := os.Stat(path)
	if err := os.WriteFile(path, []byte(`{"days":[1],"from":"07:00","until":"17:00","slackMinutes":0,"setAt":"x"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, info.ModTime().Add(time.Second), info.ModTime().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if source.Current(now).From != 420 {
		t.Fatal("a changed file must be re-read")
	}
	reads := source.reads
	source.Current(now)
	source.Current(now)
	if source.reads != reads {
		t.Fatalf("unchanged file was re-read %d times", source.reads-reads)
	}
}

func TestSourceSetAndCurrentAreSafeConcurrently(t *testing.T) {
	source, _ := newSource(t)
	now := at("2026-12-23", 10, 0)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := range 20 {
				_, _ = source.Set(Request{SlackMinutes: intp((i + j) % 30)}, now)
			}
		}()
		go func() {
			defer wg.Done()
			for range 20 {
				source.Current(now)
				source.Describe(now)
			}
		}()
	}
	wg.Wait()
}
