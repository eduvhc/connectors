package update

import (
	"os"
	"path/filepath"
)

var execve = execProgram

func Prefer(cfg Config) error {
	cfg = cfg.resolved()
	path, ok := preferred(cfg)
	if !ok {
		return nil
	}
	env := append(os.Environ(), cfg.envName(reexecSuffix)+"=1")
	return execve(path, os.Args, env)
}

func preferred(cfg Config) (string, bool) {
	if cfg.UpdateDir == "" || cfg.env(reexecSuffix) != "" {
		return "", false
	}
	path := filepath.Join(cfg.UpdateDir, cfg.Binary)
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return "", false
	}
	state, err := NewFileInstaller(cfg).ReadState(Target{Path: path})
	if err != nil {
		return "", false
	}
	if order, err := compareVersions(cfg.Version, state.Current); err != nil || order >= 0 {
		return "", false
	}
	if running, err := os.Executable(); err == nil {
		if current, err := os.Stat(running); err == nil && os.SameFile(current, info) {
			return "", false
		}
	}
	return path, true
}
