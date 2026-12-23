package update

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type InstallMethod string

const (
	InstallDirect   InstallMethod = "direct"
	InstallHomebrew InstallMethod = "homebrew"
)

type Target struct {
	Path   string
	Method InstallMethod
	Mode   os.FileMode
}

type Installer interface {
	Resolve() (Target, error)
	Replace(target Target, binary []byte) error
}

type FileInstaller struct {
	Executable   func() (string, error)
	EvalSymlinks func(string) (string, error)
	Stat         func(string) (os.FileInfo, error)
}

func DefaultInstaller() *FileInstaller {
	return &FileInstaller{
		Executable:   os.Executable,
		EvalSymlinks: filepath.EvalSymlinks,
		Stat:         os.Stat,
	}
}

func (i *FileInstaller) executable() func() (string, error) {
	if i != nil && i.Executable != nil {
		return i.Executable
	}
	return os.Executable
}

func (i *FileInstaller) evalSymlinks() func(string) (string, error) {
	if i != nil && i.EvalSymlinks != nil {
		return i.EvalSymlinks
	}
	return filepath.EvalSymlinks
}

func (i *FileInstaller) stat() func(string) (os.FileInfo, error) {
	if i != nil && i.Stat != nil {
		return i.Stat
	}
	return os.Stat
}

func DetectInstallMethod(path string) InstallMethod {
	normalized := filepath.ToSlash(path)
	if strings.Contains(normalized, "/Caskroom/") || strings.Contains(normalized, "/Cellar/") {
		return InstallHomebrew
	}
	return InstallDirect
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
	mode := info.Mode().Perm()
	if mode == 0 {
		mode = defaultExecutableMode
	}
	return Target{Path: resolved, Method: DetectInstallMethod(resolved), Mode: mode}, nil
}

func (i *FileInstaller) Replace(target Target, binary []byte) error {
	if target.Method == InstallHomebrew {
		return &ManagedInstallError{Method: target.Method, Command: HomebrewUpgradeCommand}
	}
	if strings.TrimSpace(target.Path) == "" {
		return errors.New("update target path is required")
	}
	if len(binary) == 0 {
		return errors.New("update binary is empty")
	}
	directory := filepath.Dir(target.Path)
	base := filepath.Base(target.Path)
	temp, err := os.CreateTemp(directory, "."+base+".update-*")
	if err != nil {
		return fmt.Errorf("stage update: %w", err)
	}
	tempName := temp.Name()
	remove := true
	defer func() {
		if remove {
			_ = os.Remove(tempName)
		}
	}()
	mode := target.Mode
	if mode == 0 {
		mode = defaultExecutableMode
	}
	if err := temp.Chmod(mode); err != nil {
		_ = temp.Close()
		return fmt.Errorf("set staged update mode: %w", err)
	}
	if _, err := temp.Write(binary); err != nil {
		_ = temp.Close()
		return fmt.Errorf("write staged update: %w", err)
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return fmt.Errorf("sync staged update: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close staged update: %w", err)
	}
	if err := os.Rename(tempName, target.Path); err != nil {
		return fmt.Errorf("replace executable: %w", err)
	}
	remove = false
	if directoryHandle, err := os.Open(directory); err == nil {
		_ = directoryHandle.Sync()
		_ = directoryHandle.Close()
	}
	return nil
}
