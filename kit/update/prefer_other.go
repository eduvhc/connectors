//go:build !unix

package update

import "errors"

func execProgram(string, []string, []string) error {
	return errors.New("re-exec is not supported on this platform")
}
