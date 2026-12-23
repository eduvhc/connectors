package update

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPreferredRefusesAnUntrustedOrUnrecordedBinary(t *testing.T) {
	writableDir := seedUpdateDir(t, "0.7.0", 0o755)
	if err := os.Chmod(writableDir, 0o770); err != nil {
		t.Fatal(err)
	}
	writableFile := seedUpdateDir(t, "0.7.0", 0o755)
	if err := os.Chmod(filepath.Join(writableFile, "tms"), 0o775); err != nil {
		t.Fatal(err)
	}
	unrecorded := seedUpdateDir(t, "0.7.0", 0o755)
	if err := (&FileInstaller{}).WriteState(Target{Path: filepath.Join(unrecorded, "tms")}, State{Current: "0.7.0"}); err != nil {
		t.Fatal(err)
	}
	tampered := seedUpdateDir(t, "0.7.0", 0o755)
	if err := os.WriteFile(filepath.Join(tampered, "tms"), []byte("changed"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, dir := range map[string]string{"group-writable dir": writableDir, "group-writable file": writableFile, "no recorded hash": unrecorded, "hash mismatch": tampered} {
		if path, ok := preferred(preferConfig(dir, nil)); ok {
			t.Fatalf("%s: preferred %q", name, path)
		}
	}
}

func TestPreferredHonoursTheUpdateLimit(t *testing.T) {
	dir := seedUpdateDir(t, "0.8.0", 0o755)
	cfg := preferConfig(dir, nil)
	cfg.Max = "0.7"
	if path, ok := preferred(cfg); ok {
		t.Fatalf("preferred %q above the limit", path)
	}
	cfg.Max = "0.8"
	if _, ok := preferred(cfg); !ok {
		t.Fatal("a release within the limit must be preferred")
	}
}

func TestRunClearsTheReexecGuardForTheProgram(t *testing.T) {
	t.Setenv("TMS_UPDATE_REEXEC", "1")
	seen := "unset"
	code := Run(Program{Repo: "a/b", TagPrefix: "v", Binary: "tms"}, "1.0.0", func(string) int {
		seen = os.Getenv("TMS_UPDATE_REEXEC")
		return 7
	})
	if code != 7 || seen != "" {
		t.Fatalf("code = %d, guard = %q", code, seen)
	}
}
