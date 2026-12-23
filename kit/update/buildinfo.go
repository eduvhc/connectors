package update

import (
	"runtime/debug"
	"strings"
)

const (
	developmentVersion = "dev"
	develBuildVersion  = "(devel)"
)

var readBuildInfo = debug.ReadBuildInfo

func ResolveVersion(configured string) string {
	value := strings.TrimSpace(configured)
	if value != "" && value != developmentVersion {
		return strings.TrimPrefix(value, "v")
	}
	info, ok := readBuildInfo()
	if !ok || info.Main.Version == "" || info.Main.Version == develBuildVersion {
		return developmentVersion
	}
	return strings.TrimPrefix(info.Main.Version, "v")
}
