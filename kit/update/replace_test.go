package update

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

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
