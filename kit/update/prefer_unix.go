//go:build unix

package update

import (
	"os"
	"syscall"
)

func execProgram(path string, args, env []string) error {
	return syscall.Exec(path, args, env)
}

func trustedOwner(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Geteuid() && info.Mode().Perm()&0o022 == 0
}
