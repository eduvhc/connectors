//go:build unix

package update

import "syscall"

func execProgram(path string, args, env []string) error {
	return syscall.Exec(path, args, env)
}
