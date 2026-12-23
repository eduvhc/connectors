package update

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func newInstallerAt(t *testing.T, dir string) (*FileInstaller, string) {
	t.Helper()
	running := filepath.Join(t.TempDir(), "tms")
	if err := os.WriteFile(running, []byte("image"), 0o750); err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(running)
	if err != nil {
		t.Fatal(err)
	}
	return &FileInstaller{Binary: "tms", Dir: dir, Executable: func() (string, error) { return running, nil }}, resolved
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestDetectInstallMethod(t *testing.T) {
	for path, want := range map[string]InstallMethod{
		"/Users/me/.local/share/mise/installs/github-eduvhc-connectors/0.9.0/tms": InstallMise,
		"/usr/local/bin/tms": InstallDirect,
	} {
		if got := DetectInstallMethod(path); got != want {
			t.Fatalf("DetectInstallMethod(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestReplaceInPlaceKeepsPreviousAndRestoreSwaps(t *testing.T) {
	installer, path := newInstallerAt(t, "")
	target, err := installer.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	if target.Path != path || target.Method != InstallDirect || target.Mode != 0o750 {
		t.Fatalf("target = %+v", target)
	}
	if err := installer.Replace(target, []byte("new")); err != nil {
		t.Fatal(err)
	}
	if read(t, path) != "new" || read(t, path+".previous") != "image" {
		t.Fatalf("after replace: %q %q", read(t, path), read(t, path+".previous"))
	}
	for _, name := range []string{path, path + ".previous"} {
		if info, err := os.Stat(name); err != nil || info.Mode().Perm() != 0o750 {
			t.Fatalf("mode of %s = %v, %v", name, info, err)
		}
	}
	if err := installer.Replace(target, []byte("newer")); err != nil {
		t.Fatal(err)
	}
	if read(t, path+".previous") != "new" {
		t.Fatalf("previous after second replace = %q", read(t, path+".previous"))
	}
	if err := installer.Restore(target); err != nil {
		t.Fatal(err)
	}
	if read(t, path) != "new" || read(t, path+".previous") != "newer" {
		t.Fatalf("after restore: %q %q", read(t, path), read(t, path+".previous"))
	}
	if err := installer.Restore(target); err != nil || read(t, path) != "newer" {
		t.Fatalf("second restore: %v %q", err, read(t, path))
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 2 {
		t.Fatalf("stray files: %v", entries)
	}
}

func TestRestoreWithoutPreviousFails(t *testing.T) {
	installer, _ := newInstallerAt(t, "")
	target, err := installer.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	if err := installer.Restore(target); !errors.Is(err, ErrNoPrevious) {
		t.Fatalf("restore error = %v", err)
	}
}

func TestReplaceRejectsBadInput(t *testing.T) {
	installer, path := newInstallerAt(t, "")
	if err := installer.Replace(Target{Path: path}, nil); err == nil {
		t.Fatal("expected empty binary error")
	}
	if err := installer.Replace(Target{}, []byte("x")); err == nil {
		t.Fatal("expected empty path error")
	}
}

func TestUpdateDirSeedsPreviousFromRunningBinary(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "volume", "bin")
	installer, running := newInstallerAt(t, dir)
	target, err := installer.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	if target.Path != filepath.Join(dir, "tms") || target.Running != running || target.Method != InstallDirect {
		t.Fatalf("target = %+v", target)
	}
	if err := installer.Replace(target, []byte("new")); err != nil {
		t.Fatal(err)
	}
	if read(t, target.Path) != "new" || read(t, target.Path+".previous") != "image" || read(t, running) != "image" {
		t.Fatal("update dir must hold new and previous and leave the image binary alone")
	}
	if err := installer.Restore(target); err != nil || read(t, target.Path) != "image" {
		t.Fatalf("restore in update dir: %v %q", err, read(t, target.Path))
	}
}

func TestUpdateDirOverManagedExecutableIsDirect(t *testing.T) {
	dir := t.TempDir()
	installer, _ := newInstallerAt(t, dir)
	installer.EvalSymlinks = func(string) (string, error) { return "/home/x/.local/share/mise/installs/y/1/tms", nil }
	installer.Stat = func(string) (os.FileInfo, error) { return os.Stat(os.Args[0]) }
	target, err := installer.Resolve()
	if err != nil || target.Method != InstallDirect {
		t.Fatalf("target = %+v, %v", target, err)
	}
}

func TestResolveDetectsManagedAndUnwritable(t *testing.T) {
	installer, path := newInstallerAt(t, "")
	installer.EvalSymlinks = func(string) (string, error) { return "/x/mise/installs/y/tms", nil }
	installer.Stat = func(string) (os.FileInfo, error) { return os.Stat(path) }
	if target, err := installer.Resolve(); err != nil || target.Method != InstallMise {
		t.Fatalf("mise target = %+v, %v", target, err)
	}
	dir := filepath.Dir(path)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	installer, _ = newInstallerAt(t, "")
	installer.Executable = func() (string, error) { return path, nil }
	if target, err := installer.Resolve(); err != nil || target.Method != InstallReadOnly {
		t.Fatalf("read-only target = %+v, %v", target, err)
	}
}

func TestReplaceInUnwritableUpdateDirIsRefusal(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	locked := t.TempDir()
	if err := os.Chmod(locked, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
	installer, _ := newInstallerAt(t, filepath.Join(locked, "bin"))
	target, _ := installer.Resolve()
	var managed *ManagedInstallError
	if err := installer.Replace(target, []byte("x")); !errors.As(err, &managed) || managed.Method != InstallReadOnly {
		t.Fatalf("replace error = %v", err)
	}
}

func TestInspectionErrors(t *testing.T) {
	directory := t.TempDir()
	if _, err := (&FileInstaller{Executable: func() (string, error) { return directory, nil }}).Resolve(); err == nil {
		t.Fatal("expected non-regular executable error")
	}
	if _, err := (&FileInstaller{Executable: func() (string, error) { return filepath.Join(directory, "missing"), nil }}).Resolve(); err == nil {
		t.Fatal("expected missing executable error")
	}
}

func TestStateRoundTrip(t *testing.T) {
	installer, path := newInstallerAt(t, "")
	target := Target{Path: path}
	if state, err := installer.ReadState(target); err != nil || state.Current != "" {
		t.Fatalf("empty state = %+v, %v", state, err)
	}
	want := State{Current: "0.7.0", Previous: "0.6.0", ReleaseURL: "https://example.test/r"}
	if err := installer.WriteState(target, want); err != nil {
		t.Fatal(err)
	}
	got, err := installer.ReadState(target)
	if err != nil || got.Current != want.Current || got.Previous != want.Previous || got.ReleaseURL != want.ReleaseURL {
		t.Fatalf("state = %+v, %v", got, err)
	}
	if err := os.WriteFile(statePath(target), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := installer.ReadState(target); err == nil {
		t.Fatal("expected corrupt state error")
	}
}
