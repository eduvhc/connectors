//go:build !unix

package client

import (
	"errors"
	"os"
)

func tryLockFile(*os.File) (bool, error) {
	return false, errors.New("token locking needs a unix system")
}

func unlockFile(*os.File) {}
