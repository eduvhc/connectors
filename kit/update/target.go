package update

import (
	"os"
	"path/filepath"
	"strings"
)

type InstallMethod string

const (
	InstallDirect   InstallMethod = "direct"
	InstallMise     InstallMethod = "mise"
	InstallReadOnly InstallMethod = "readonly"
)

type Target struct {
	Path    string
	Running string
	Method  InstallMethod
	Mode    os.FileMode
}

func DetectInstallMethod(path string) InstallMethod {
	if strings.Contains(filepath.ToSlash(path), "/mise/installs/") {
		return InstallMise
	}
	return InstallDirect
}

func executableMode(mode os.FileMode) os.FileMode {
	if mode == 0 {
		return defaultExecutableMode
	}
	return mode
}
