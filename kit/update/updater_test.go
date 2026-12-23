package update

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func directInstaller() *fakeInstaller {
	return &fakeInstaller{target: Target{Path: "/tmp/tms", Method: InstallDirect, Mode: 0o755}}
}

func TestCheckReportsAvailability(t *testing.T) {
	source := &fakeSource{release: Release{Version: "0.7.0", URL: "https://example.test/r"}}
	u := newTestUpdater("0.6.0", source, directInstaller())
	result, err := u.Check(context.Background())
	if err != nil || !result.UpdateAvailable || result.Updated || result.LatestVersion != "0.7.0" || result.InstallMethod != InstallDirect {
		t.Fatalf("check = %+v, %v", result, err)
	}
	u.version = "0.8.0"
	if result, err = u.Check(context.Background()); err != nil || result.UpdateAvailable {
		t.Fatalf("ahead check = %+v, %v", result, err)
	}
	source.latestErr = errors.New("github unavailable")
	if _, err = u.Check(context.Background()); err == nil || !strings.Contains(err.Error(), "github unavailable") {
		t.Fatalf("latest failure = %v", err)
	}
}

func TestApplyInstallsAndRecordsState(t *testing.T) {
	source := releaseWith(t, []byte("new-binary"))
	installer := directInstaller()
	u := newTestUpdater("0.6.0", source, installer)
	result, err := u.Apply(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !result.Updated || !result.RestartRequired || result.CurrentVersion != "0.6.0" || result.LatestVersion != "0.7.0" {
		t.Fatalf("apply = %+v", result)
	}
	if string(installer.replaced) != "new-binary" || installer.replaceCalls != 1 {
		t.Fatalf("replace = %d %q", installer.replaceCalls, installer.replaced)
	}
	if len(source.downloads) != 2 || source.downloads[0].limit != maxChecksumSize || source.downloads[1].limit != maxArchiveSize {
		t.Fatalf("downloads = %+v", source.downloads)
	}
	if len(installer.written) != 1 || installer.written[0].Current != "0.7.0" || installer.written[0].Previous != "0.6.0" || installer.written[0].ReleaseURL != "https://example.test/release" || installer.written[0].UpdatedAt.IsZero() {
		t.Fatalf("state = %+v", installer.written)
	}
}

func TestApplyWhenCurrentDoesNothing(t *testing.T) {
	source := releaseWith(t, []byte("new-binary"))
	installer := directInstaller()
	u := newTestUpdater("0.7.0", source, installer)
	result, err := u.Apply(context.Background())
	if err != nil || result.Updated || result.UpdateAvailable || len(source.downloads) != 0 || installer.replaceCalls != 0 || len(installer.written) != 0 {
		t.Fatalf("up-to-date apply = %+v, %v", result, err)
	}
}

func TestApplyRefusesManagedAndReadOnlyBeforeNetwork(t *testing.T) {
	source := releaseWith(t, []byte("x"))
	installer := &fakeInstaller{target: Target{Path: "/x/mise/installs/y/tms", Method: InstallMise}}
	u := newTestUpdater("0.6.0", source, installer)
	result, err := u.Apply(context.Background())
	var managed *ManagedInstallError
	if !errors.As(err, &managed) || managed.Command != "mise upgrade github:eduvhc/connectors" {
		t.Fatalf("managed error = %v", err)
	}
	if result.InstallMethod != InstallMise || result.UpdateCommand != managed.Command || result.CurrentVersion != "0.6.0" || result.LatestVersion != "" {
		t.Fatalf("managed result = %+v", result)
	}
	installer.target.Method = InstallReadOnly
	_, err = u.Apply(context.Background())
	if !errors.As(err, &managed) || managed.Method != InstallReadOnly || !strings.Contains(err.Error(), "TMS_UPDATE_DIR") {
		t.Fatalf("read-only error = %v", err)
	}
	if _, err = u.Rollback(context.Background()); !errors.As(err, &managed) {
		t.Fatalf("read-only rollback error = %v", err)
	}
	if source.latestCalls != 0 || len(source.downloads) != 0 || installer.replaceCalls != 0 || installer.restoreCalls != 0 {
		t.Fatal("refusals must come before network and writes")
	}
	installer.target.Method = InstallMise
	check, err := u.Check(context.Background())
	if err != nil || !check.UpdateAvailable || check.InstallMethod != InstallMise || check.UpdateCommand != "mise upgrade github:eduvhc/connectors" {
		t.Fatalf("managed check = %+v, %v", check, err)
	}
}

func TestApplyRejectsUnsupportedPlatformBeforeNetwork(t *testing.T) {
	source := releaseWith(t, []byte("x"))
	u := newTestUpdater("0.6.0", source, directInstaller())
	u.goos = "windows"
	if _, err := u.Check(context.Background()); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("check error = %v", err)
	}
	if _, err := u.Apply(context.Background()); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("apply error = %v", err)
	}
	if source.latestCalls != 0 {
		t.Fatal("unsupported platform must fail before network")
	}
}

func TestApplyVerificationFailuresDoNotReplace(t *testing.T) {
	archiveName := archiveAssetName("tms", "0.7.0", "linux", "amd64")
	good := releaseWith(t, []byte("new-binary"))
	tests := map[string]func(*fakeSource){
		"checksum mismatch": func(s *fakeSource) {
			s.files["https://example.test/checksums"] = manifestFor([]byte("different"), archiveName)
		},
		"checksum entry missing": func(s *fakeSource) {
			s.files["https://example.test/checksums"] = manifestFor([]byte("x"), "other.tar.gz")
		},
		"invalid archive": func(s *fakeSource) {
			bad := []byte("not-a-tar")
			s.files["https://example.test/archive"] = bad
			s.files["https://example.test/checksums"] = manifestFor(bad, archiveName)
		},
		"checksums download": func(s *fakeSource) {
			s.downloadErr = map[string]error{"https://example.test/checksums": errors.New("network down")}
		},
		"archive asset missing": func(s *fakeSource) { s.release.Assets = s.release.Assets[:1] },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			source := &fakeSource{release: good.release, files: map[string][]byte{}}
			source.release.Assets = append([]Asset(nil), good.release.Assets...)
			for key, value := range good.files {
				source.files[key] = value
			}
			mutate(source)
			installer := directInstaller()
			if _, err := newTestUpdater("0.6.0", source, installer).Apply(context.Background()); err == nil {
				t.Fatal("expected error")
			}
			if installer.replaceCalls != 0 || len(installer.written) != 0 {
				t.Fatal("nothing may be installed after a failed verification")
			}
		})
	}
	installer := directInstaller()
	installer.replaceErr = errors.New("disk full")
	if _, err := newTestUpdater("0.6.0", good, installer).Apply(context.Background()); err == nil || !strings.Contains(err.Error(), "disk full") || len(installer.written) != 0 {
		t.Fatalf("replace failure = %v", err)
	}
}

func TestRollbackReportsVersionsAndSwapsState(t *testing.T) {
	installer := directInstaller()
	installer.state = State{Current: "0.7.0", Previous: "0.6.0", ReleaseURL: "https://example.test/r"}
	u := newTestUpdater("0.7.0", &fakeSource{}, installer)
	result, err := u.Rollback(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !result.RolledBack || !result.RestartRequired || result.CurrentVersion != "0.7.0" || result.RestoredVersion != "0.6.0" || installer.restoreCalls != 1 {
		t.Fatalf("rollback = %+v", result)
	}
	if len(installer.written) != 1 || installer.written[0].Current != "0.6.0" || installer.written[0].Previous != "0.7.0" {
		t.Fatalf("state = %+v", installer.written)
	}
}

func TestRollbackWithoutPreviousIsClear(t *testing.T) {
	installer := directInstaller()
	installer.restoreErr = ErrNoPrevious
	_, err := newTestUpdater("0.7.0", &fakeSource{}, installer).Rollback(context.Background())
	if !errors.Is(err, ErrNoPrevious) || !strings.Contains(err.Error(), "no previous version") {
		t.Fatalf("rollback error = %v", err)
	}
	if len(installer.written) != 0 {
		t.Fatal("state must not change on a failed rollback")
	}
}

func TestRollbackWithoutRecordedVersion(t *testing.T) {
	installer := directInstaller()
	result, err := newTestUpdater("0.7.0", &fakeSource{}, installer).Rollback(context.Background())
	if err != nil || !result.RolledBack || result.RestoredVersion != "" || len(installer.written) != 0 {
		t.Fatalf("rollback = %+v, %v, %+v", result, err, installer.written)
	}
}

func TestMaxPinReachesSource(t *testing.T) {
	source := &fakeSource{release: Release{Version: "0.7.0"}}
	u := newTestUpdater("0.6.0", source, directInstaller())
	u.cfg.Max = "0.7"
	result, err := u.Check(context.Background())
	if err != nil || result.Max != "0.7" || source.accepted("0.8.0") || !source.accepted("0.7.9") {
		t.Fatalf("check = %+v, %v", result, err)
	}
	u.cfg.Max = "bad"
	if _, err := u.Check(context.Background()); err == nil {
		t.Fatal("expected invalid pin error")
	}
}
