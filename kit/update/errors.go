package update

import (
	"errors"
	"fmt"
)

var ErrNoPrevious = errors.New("no previous version to roll back to")

type ManagedInstallError struct {
	Method  InstallMethod
	Command string
	Hint    string
}

func (e *ManagedInstallError) Error() string {
	switch {
	case e.Command != "":
		return fmt.Sprintf("installed with %s; update with: %s", e.Method, e.Command)
	case e.Hint != "":
		return fmt.Sprintf("cannot replace the binary (%s): %s", e.Method, e.Hint)
	}
	return fmt.Sprintf("installed with %s; update with that package manager", e.Method)
}
