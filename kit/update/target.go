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
	InstallHomebrew InstallMethod = "homebrew"
	InstallNix      InstallMethod = "nix"
	InstallReadOnly InstallMethod = "readonly"
)

type Target struct {
	Path    string
	Running string
	Method  InstallMethod
	Mode    os.FileMode
}

func DetectInstallMethod(path string) InstallMethod {
	slashed := filepath.ToSlash(path)
	switch {
	case strings.Contains(slashed, "/mise/installs/"):
		return InstallMise
	case strings.Contains(slashed, "/Cellar/"), strings.Contains(slashed, "/Caskroom/"):
		return InstallHomebrew
	case strings.Contains(slashed, "/nix/store/"):
		return InstallNix
	}
	return InstallDirect
}

func executableMode(mode os.FileMode) os.FileMode {
	if mode == 0 {
		return defaultExecutableMode
	}
	return mode
}
