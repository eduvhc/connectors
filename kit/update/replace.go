package update

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func previousPath(path string) string {
	return path + ".previous"
}

func (i *FileInstaller) Replace(target Target, binary []byte) error {
	if strings.TrimSpace(target.Path) == "" {
		return errors.New("update target path is required")
	}
	if len(binary) == 0 {
		return errors.New("update binary is empty")
	}
	if err := os.MkdirAll(filepath.Dir(target.Path), 0o755); err != nil {
		return readOnlyOr(err, target, "create update directory")
	}
	digest := sha256Hex(binary)
	if installed, err := fileSHA256(target.Path); err == nil && installed == digest {
		return nil
	}
	if err := keepPrevious(target, digest); err != nil {
		return readOnlyOr(err, target, "keep previous binary")
	}
	if err := writeAtomic(target.Path, binary, executableMode(target.Mode)); err != nil {
		return readOnlyOr(err, target, "replace executable")
	}
	return nil
}

func keepPrevious(target Target, incoming string) error {
	source := target.Path
	if _, err := os.Stat(source); errors.Is(err, os.ErrNotExist) {
		source = target.Running
	}
	if source == "" {
		return nil
	}
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	if sha256Hex(data) == incoming {
		return nil
	}
	return writeAtomic(previousPath(target.Path), data, info.Mode().Perm())
}

func readOnlyOr(err error, target Target, action string) error {
	if unwritable(err) {
		return &ManagedInstallError{Method: InstallReadOnly, Hint: fmt.Sprintf("%s is not writable", filepath.Dir(target.Path))}
	}
	return fmt.Errorf("%s: %w", action, err)
}
