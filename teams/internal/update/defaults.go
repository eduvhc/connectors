package update

import (
	"fmt"
	"os"
	"time"
)

const (
	projectName     = "tms"
	binaryName      = "tms"
	repositoryOwner = "eduvhc"
	repositoryName  = "connectors"
	tagPrefix       = "teams/"
	defaultAPIBase  = "https://api.github.com"
	githubAccept    = "application/vnd.github+json"
	githubAPIVer    = "2022-11-28"
	archiveSuffix   = ".tar.gz"
	checksumsSuffix = "_checksums.txt"
	userAgentPrefix = "tms"

	HomebrewUpgradeCommand = "brew upgrade --cask eduvhc/tap/tms"

	maxReleaseBytes = 4 << 20
	maxChecksumSize = 1 << 20
	maxArchiveSize  = 128 << 20
	maxBinarySize   = 128 << 20

	requestTimeout        = 2 * time.Minute
	defaultExecutableMode = os.FileMode(0o755)
	maxErrorBodyBytes     = 4 << 10
)

func archiveAssetName(version, goos, goarch string) string {
	return fmt.Sprintf("%s_%s_%s_%s%s", projectName, version, goos, goarch, archiveSuffix)
}

func checksumsAssetName(version string) string {
	return fmt.Sprintf("%s_%s%s", projectName, version, checksumsSuffix)
}

func userAgent(version string) string {
	if version == "" {
		return userAgentPrefix
	}
	return userAgentPrefix + "/" + version
}
