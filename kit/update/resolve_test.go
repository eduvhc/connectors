package update

import (
	"os"
	"path/filepath"
	"testing"
)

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

func TestInspectionErrors(t *testing.T) {
	directory := t.TempDir()
	if _, err := (&FileInstaller{Executable: func() (string, error) { return directory, nil }}).Resolve(); err == nil {
		t.Fatal("expected non-regular executable error")
	}
	if _, err := (&FileInstaller{Executable: func() (string, error) { return filepath.Join(directory, "missing"), nil }}).Resolve(); err == nil {
		t.Fatal("expected missing executable error")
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
