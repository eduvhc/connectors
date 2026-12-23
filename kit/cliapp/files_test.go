package cliapp

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWritePrivateFileLeavesExistingDirectoryMode(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WritePrivateFile(filepath.Join(dir, "out.json"), []byte("{}")); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Fatalf("existing directory mode = %v", info.Mode().Perm())
	}
}

func TestEnsurePrivateDirRestrictsOnlyCreatedDirectories(t *testing.T) {
	root := t.TempDir()
	if err := os.Chmod(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := EnsurePrivateDir(filepath.Join(root, "a", "b")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(root, "a"), filepath.Join(root, "a", "b")} {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0o700 {
			t.Fatalf("%s mode = %v, %v", path, info.Mode().Perm(), err)
		}
	}
	info, _ := os.Stat(root)
	if info.Mode().Perm() != 0o755 {
		t.Fatalf("root mode = %v", info.Mode().Perm())
	}
}
