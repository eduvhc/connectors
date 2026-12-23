package update

import (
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
