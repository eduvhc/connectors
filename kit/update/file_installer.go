package update

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

type FileInstaller struct {
	Binary       string
	Dir          string
	Executable   func() (string, error)
	EvalSymlinks func(string) (string, error)
	Stat         func(string) (os.FileInfo, error)
	Link         func(oldname, newname string) error
}

func NewFileInstaller(cfg Config) *FileInstaller {
	return &FileInstaller{Binary: cfg.Binary, Dir: cfg.UpdateDir}
}

func (i *FileInstaller) executable() func() (string, error) {
	if i.Executable != nil {
		return i.Executable
	}
	return os.Executable
}

func (i *FileInstaller) evalSymlinks() func(string) (string, error) {
	if i.EvalSymlinks != nil {
		return i.EvalSymlinks
	}
	return filepath.EvalSymlinks
}

func (i *FileInstaller) link() func(string, string) error {
	if i.Link != nil {
		return i.Link
	}
	return os.Link
}

func (i *FileInstaller) stat() func(string) (os.FileInfo, error) {
	if i.Stat != nil {
		return i.Stat
	}
	return os.Stat
}

func (i *FileInstaller) Resolve() (Target, error) {
	executablePath, err := i.executable()()
	if err != nil {
		return Target{}, fmt.Errorf("locate executable: %w", err)
	}
	resolved, err := i.evalSymlinks()(executablePath)
	if err != nil {
		return Target{}, fmt.Errorf("resolve executable %s: %w", executablePath, err)
	}
	info, err := i.stat()(resolved)
	if err != nil {
		return Target{}, fmt.Errorf("inspect executable %s: %w", resolved, err)
	}
	if !info.Mode().IsRegular() {
		return Target{}, fmt.Errorf("executable %s is not a regular file", resolved)
	}
	target := Target{Path: resolved, Running: resolved, Method: InstallDirect, Mode: executableMode(info.Mode().Perm())}
	if i.Dir != "" {
		target.Path = filepath.Join(i.Dir, i.Binary)
		return target, nil
	}
	target.Method = DetectInstallMethod(resolved)
	if target.Method == InstallDirect && !writableDir(filepath.Dir(resolved)) {
		target.Method = InstallReadOnly
	}
	return target, nil
}

func writableDir(directory string) bool {
	probe, err := os.CreateTemp(directory, ".update-probe-*")
	if err != nil {
		return false
	}
	_ = probe.Close()
	_ = os.Remove(probe.Name())
	return true
}

func unwritable(err error) bool {
	return errors.Is(err, os.ErrPermission) || errors.Is(err, syscall.EROFS)
}
