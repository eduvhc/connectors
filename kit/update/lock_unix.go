//go:build unix

package update

import (
	"context"
	"errors"
	"syscall"
)

func (i *FileInstaller) Lock(ctx context.Context, target Target) (func(), error) {
	file, err := i.openLockFile(target)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, lockWait)
	defer cancel()
	for {
		err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() {
				_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
				_ = file.Close()
			}, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			_ = file.Close()
			return nil, err
		}
		if err := waitFor(ctx, lockPoll); err != nil {
			_ = file.Close()
			return nil, errors.New("another update is running: " + err.Error())
		}
	}
}
