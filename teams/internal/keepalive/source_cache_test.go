package keepalive

import (
	"os"
	"sync"
	"testing"
	"time"
)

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
