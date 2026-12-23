package update

import (
	"errors"
	"fmt"
	"os"
)

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func (i *FileInstaller) Restore(target Target) error {
	previous := previousPath(target.Path)
	swap := target.Path + ".swap"
	if exists(swap) {
		switch {
		case !exists(target.Path):
			if err := os.Rename(swap, target.Path); err != nil {
				return fmt.Errorf("recover interrupted rollback: %w", err)
			}
		case !exists(previous):
			if err := os.Rename(swap, previous); err != nil {
				return fmt.Errorf("recover interrupted rollback: %w", err)
			}
			return nil
		default:
			_ = os.Remove(swap)
		}
	}
	_, err := os.Stat(previous)
	if errors.Is(err, os.ErrNotExist) {
		return ErrNoPrevious
	} else if err != nil {
		return fmt.Errorf("inspect previous binary: %w", err)
	}
	if err := i.stageSwap(target, swap); err != nil {
		return readOnlyOr(err, target, "stage rollback")
	}
	if err := os.Rename(previous, target.Path); err != nil {
		_ = os.Remove(swap)
		return readOnlyOr(err, target, "restore previous binary")
	}
	if err := os.Rename(swap, previous); err != nil {
		return fmt.Errorf("keep replaced binary (recover from %s): %w", swap, err)
	}
	return nil
}

func (i *FileInstaller) stageSwap(target Target, swap string) error {
	if err := i.link()(target.Path, swap); err == nil {
		return nil
	}
	info, err := os.Stat(target.Path)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(target.Path)
	if err != nil {
		return err
	}
	return writeAtomic(swap, data, info.Mode().Perm())
}
