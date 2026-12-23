package update

import (
	"errors"
	"fmt"
	"os"
)

func (i *FileInstaller) Restore(target Target) error {
	previous := previousPath(target.Path)
	if _, err := os.Stat(previous); errors.Is(err, os.ErrNotExist) {
		return ErrNoPrevious
	} else if err != nil {
		return fmt.Errorf("inspect previous binary: %w", err)
	}
	swap := target.Path + ".swap"
	_ = os.Remove(swap)
	if err := os.Link(target.Path, swap); err != nil {
		return readOnlyOr(err, target, "stage rollback")
	}
	if err := os.Rename(previous, target.Path); err != nil {
		_ = os.Remove(swap)
		return readOnlyOr(err, target, "restore previous binary")
	}
	if err := os.Rename(swap, previous); err != nil {
		return fmt.Errorf("keep replaced binary: %w", err)
	}
	return nil
}
