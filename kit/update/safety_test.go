package update

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSecondApplyBeforeRestartKeepsThePreviousBinary(t *testing.T) {
	source := releaseWith(t, []byte("new-binary"))
	installer := directInstaller()
	installer.state = State{Current: "0.7.0", Previous: "0.6.0"}
	u := newTestUpdater("0.6.0", source, installer)
	result, err := u.Apply(context.Background())
	if err != nil || result.Updated || result.UpdateAvailable || !result.RestartRequired || installer.replaceCalls != 0 || len(source.downloads) != 0 {
		t.Fatalf("apply = %+v, %v, replaces %d", result, err, installer.replaceCalls)
	}
}

func TestApplyAfterANewerReleaseRecordsTheInstalledVersionAsPrevious(t *testing.T) {
	source := releaseWith(t, []byte("new-binary"))
	installer := directInstaller()
	installer.state = State{Current: "0.6.5", Previous: "0.6.0", SHA256: "abc", ReleaseURL: "https://example.test/old"}
	u := newTestUpdater("0.6.0", source, installer)
	if _, err := u.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := installer.written[0]
	if got.Previous != "0.6.5" || got.PreviousSHA256 != "abc" || got.PreviousReleaseURL != "https://example.test/old" || got.SHA256 == "" {
		t.Fatalf("state = %+v", got)
	}
}

func TestApplyIgnoresADriftedState(t *testing.T) {
	source := releaseWith(t, []byte("new-binary"))
	installer := directInstaller()
	installer.state = State{Current: "0.9.0", Drifted: true}
	result, err := newTestUpdater("0.6.0", source, installer).Apply(context.Background())
	if err != nil || !result.Updated || installer.written[0].Previous != "0.6.0" {
		t.Fatalf("apply = %+v, %v, %+v", result, err, installer.written)
	}
}

func TestRollbackWithoutPreviousClearsTheCurrentVersion(t *testing.T) {
	installer := directInstaller()
	installer.state = State{Current: "0.7.0", SHA256: "new", PreviousSHA256: "old"}
	if _, err := newTestUpdater("0.7.0", &fakeSource{}, installer).Rollback(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(installer.written) != 1 || installer.written[0].Current != "" || installer.written[0].SHA256 != "old" || installer.written[0].PreviousSHA256 != "new" {
		t.Fatalf("state = %+v", installer.written)
	}
}

func TestRollbackTwiceKeepsReleaseURLsPerVersion(t *testing.T) {
	installer := directInstaller()
	installer.state = State{Current: "0.7.0", Previous: "0.6.0", ReleaseURL: "https://example.test/7", PreviousReleaseURL: "https://example.test/6"}
	u := newTestUpdater("0.7.0", &fakeSource{}, installer)
	if _, err := u.Rollback(context.Background()); err != nil {
		t.Fatal(err)
	}
	first := installer.written[0]
	if first.Current != "0.6.0" || first.ReleaseURL != "https://example.test/6" || first.PreviousReleaseURL != "https://example.test/7" {
		t.Fatalf("state = %+v", first)
	}
	installer.state = first
	if _, err := u.Rollback(context.Background()); err != nil {
		t.Fatal(err)
	}
	second := installer.written[1]
	if second.Current != "0.7.0" || second.ReleaseURL != "https://example.test/7" {
		t.Fatalf("state = %+v", second)
	}
}

func TestRollbackHonoursContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	installer := directInstaller()
	if _, err := newTestUpdater("0.7.0", &fakeSource{}, installer).Rollback(ctx); err == nil || installer.restoreCalls != 0 {
		t.Fatalf("error = %v", err)
	}
}

func TestReadStateReportsDriftFromTheBinary(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tms")
	installer := &FileInstaller{}
	target := Target{Path: path}
	if err := os.WriteFile(path, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := installer.WriteState(target, State{Current: "0.7.0", SHA256: sha256Hex([]byte("bin"))}); err != nil {
		t.Fatal(err)
	}
	if state, err := installer.ReadState(target); err != nil || state.Drifted || state.Current != "0.7.0" {
		t.Fatalf("state = %+v, %v", state, err)
	}
	if err := os.WriteFile(path, []byte("other"), 0o755); err != nil {
		t.Fatal(err)
	}
	if state, _ := installer.ReadState(target); !state.Drifted {
		t.Fatalf("state = %+v", state)
	}
}

func TestReplaceWithTheInstalledBinaryKeepsPrevious(t *testing.T) {
	installer, path := newInstallerAt(t, "")
	target, _ := installer.Resolve()
	if err := installer.Replace(target, []byte("new")); err != nil {
		t.Fatal(err)
	}
	if err := installer.Replace(target, []byte("new")); err != nil {
		t.Fatal(err)
	}
	if read(t, path) != "new" || read(t, path+".previous") != "image" {
		t.Fatalf("after repeat: %q %q", read(t, path), read(t, path+".previous"))
	}
}

func TestRestoreCopiesWhenHardlinksFail(t *testing.T) {
	installer, path := newInstallerAt(t, "")
	installer.Link = func(string, string) error { return os.ErrPermission }
	target, _ := installer.Resolve()
	if err := installer.Replace(target, []byte("new")); err != nil {
		t.Fatal(err)
	}
	if err := installer.Restore(target); err != nil {
		t.Fatal(err)
	}
	if read(t, path) != "image" || read(t, path+".previous") != "new" {
		t.Fatalf("after restore: %q %q", read(t, path), read(t, path+".previous"))
	}
}

func TestRestoreRecoversFromAnInterruptedSwap(t *testing.T) {
	installer, path := newInstallerAt(t, "")
	target, _ := installer.Resolve()
	if err := os.WriteFile(path+".swap", []byte("only-copy"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".previous", []byte("image"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := installer.Restore(target); err != nil {
		t.Fatal(err)
	}
	if read(t, path) != "image" || read(t, path+".previous") != "only-copy" {
		t.Fatalf("target-missing recovery: %q %q", read(t, path), read(t, path+".previous"))
	}
	if err := os.Remove(path + ".previous"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".swap", []byte("displaced"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := installer.Restore(target); err != nil {
		t.Fatal(err)
	}
	if read(t, path) != "image" || read(t, path+".previous") != "displaced" {
		t.Fatalf("previous-missing recovery: %q %q", read(t, path), read(t, path+".previous"))
	}
}

func TestLockSerializesAndHonoursContext(t *testing.T) {
	installer, _ := newInstallerAt(t, "")
	target, _ := installer.Resolve()
	unlock, err := installer.Lock(context.Background(), target)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if _, err := installer.Lock(ctx, target); err == nil {
		t.Fatal("second lock must wait for the first and give up with the context")
	}
	unlock()
	again, err := installer.Lock(context.Background(), target)
	if err != nil {
		t.Fatal(err)
	}
	again()
}
