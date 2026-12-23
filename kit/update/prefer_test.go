package update

import (
	"os"
	"path/filepath"
	"testing"
)

func preferConfig(dir string, env map[string]string) Config {
	cfg := testConfig()
	cfg.UpdateDir = dir
	cfg.Getenv = func(name string) string { return env[name] }
	return cfg
}

func seedUpdateDir(t *testing.T, version string, mode os.FileMode) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "tms")
	if err := os.WriteFile(path, []byte("bin"), mode); err != nil {
		t.Fatal(err)
	}
	if err := (&FileInstaller{}).WriteState(Target{Path: path}, State{Current: version, SHA256: sha256Hex([]byte("bin"))}); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestPreferredPicksNewerBinaryInUpdateDir(t *testing.T) {
	dir := seedUpdateDir(t, "0.7.0", 0o755)
	path, ok := preferred(preferConfig(dir, nil))
	if !ok || path != filepath.Join(dir, "tms") {
		t.Fatalf("preferred = %q, %v", path, ok)
	}
}

func TestPreferredSkipsWhenNotNewerOrUnavailable(t *testing.T) {
	cases := map[string]Config{
		"same version":    preferConfig(seedUpdateDir(t, "0.6.0", 0o755), nil),
		"older version":   preferConfig(seedUpdateDir(t, "0.5.0", 0o755), nil),
		"not executable":  preferConfig(seedUpdateDir(t, "0.7.0", 0o644), nil),
		"no update dir":   preferConfig("", nil),
		"empty dir":       preferConfig(t.TempDir(), nil),
		"already re-exec": preferConfig(seedUpdateDir(t, "0.7.0", 0o755), map[string]string{"TMS_UPDATE_REEXEC": "1"}),
	}
	for name, cfg := range cases {
		if path, ok := preferred(cfg); ok {
			t.Fatalf("%s: preferred %q", name, path)
		}
	}
	cfg := preferConfig(seedUpdateDir(t, "0.7.0", 0o755), nil)
	cfg.Version = "dev"
	if _, ok := preferred(cfg); ok {
		t.Fatal("a development build must not be replaced by a re-exec")
	}
}

func TestPreferExecsWithGuard(t *testing.T) {
	dir := seedUpdateDir(t, "0.7.0", 0o755)
	var gotPath string
	var gotEnv []string
	previous := execve
	execve = func(path string, _ []string, env []string) error {
		gotPath, gotEnv = path, env
		return nil
	}
	t.Cleanup(func() { execve = previous })
	if err := Prefer(preferConfig(dir, nil)); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, entry := range gotEnv {
		found = found || entry == "TMS_UPDATE_REEXEC=1"
	}
	if gotPath != filepath.Join(dir, "tms") || !found {
		t.Fatalf("exec = %q found guard %v", gotPath, found)
	}
	gotPath = ""
	if err := Prefer(preferConfig(dir, map[string]string{"TMS_UPDATE_REEXEC": "1"})); err != nil || gotPath != "" {
		t.Fatalf("guarded exec = %q, %v", gotPath, err)
	}
}
