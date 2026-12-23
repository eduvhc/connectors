package update

import (
	"os"
	"time"
)

const (
	defaultAPIBase  = "https://api.github.com"
	githubAccept    = "application/vnd.github+json"
	githubAPIVer    = "2022-11-28"
	archiveSuffix   = ".tar.gz"
	checksumsSuffix = "_checksums.txt"

	updateDirSuffix = "UPDATE_DIR"
	updateMaxSuffix = "UPDATE_MAX"
	allowSuffix     = "ALLOW_UPDATE"
	reexecSuffix    = "UPDATE_REEXEC"

	maxReleaseBytes = 4 << 20
	maxChecksumSize = 1 << 20
	maxArchiveSize  = 128 << 20
	maxBinarySize   = 128 << 20

	requestTimeout        = 2 * time.Minute
	defaultExecutableMode = os.FileMode(0o755)
	maxErrorBodyBytes     = 4 << 10
)
