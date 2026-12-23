package update

import (
	"context"
	"os"
	"path/filepath"
	"time"
)

type Locker interface {
	Lock(ctx context.Context, target Target) (unlock func(), err error)
}

func (u *Updater) lock(ctx context.Context, target Target) (func(), error) {
	if locker, ok := u.installer.(Locker); ok {
		return locker.Lock(ctx, target)
	}
	return func() {}, nil
}

func lockPath(target Target) string {
	return target.Path + ".update.lock"
}

func (i *FileInstaller) openLockFile(target Target) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(target.Path), 0o755); err != nil {
		return nil, readOnlyOr(err, target, "create update directory")
	}
	file, err := os.OpenFile(lockPath(target), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, readOnlyOr(err, target, "open update lock")
	}
	return file, nil
}

func waitFor(ctx context.Context, interval time.Duration) error {
	timer := time.NewTimer(interval)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
