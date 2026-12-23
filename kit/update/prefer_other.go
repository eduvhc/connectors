//go:build !unix

package update

import (
	"errors"
	"os"
)

func execProgram(string, []string, []string) error {
	return errors.New("re-exec is not supported on this platform")
}

func trustedOwner(os.FileInfo) bool { return false }
