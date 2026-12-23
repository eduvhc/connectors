package cli

import (
	"runtime/debug"
	"strings"
)

const (
	developmentVersion = "dev"
	develBuildVersion  = "(devel)"
)

func ResolveVersion(ldflagsVersion string) string {
	value := strings.TrimSpace(ldflagsVersion)
	if value != "" && value != developmentVersion {
		return strings.TrimPrefix(value, "v")
	}
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" || info.Main.Version == develBuildVersion {
		if value != "" {
			return value
		}
		return developmentVersion
	}
	return strings.TrimPrefix(info.Main.Version, "v")
}
