package client

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

func (s *Session) lock(ctx context.Context) (*os.File, error) {
	if err := s.ensureDataDir(); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(filepath.Join(s.cfg.DataDir, tokenLockFileName), os.O_CREATE|os.O_RDWR, privateFileMode)
	if err != nil {
		return nil, err
	}
	if err := file.Chmod(privateFileMode); err != nil {
		file.Close()
		return nil, err
	}
	waited := s.lockWait
	for {
		locked, err := tryLockFile(file)
		if err != nil {
			file.Close()
			return nil, err
		}
		if locked {
			return file, nil
		}
		if waited <= 0 {
			file.Close()
			return nil, fmt.Errorf("timed out waiting for %s: another tms process holds the sign-in", tokenLockFileName)
		}
		if err := sleepContext(ctx, lockPollInterval); err != nil {
			file.Close()
			return nil, err
		}
		waited -= lockPollInterval
	}
}

func unlock(file *os.File) {
	unlockFile(file)
	_ = file.Close()
}
