package update

import (
	"os"
	"time"
)

var maxExpandedSize int64 = 2 * maxBinarySize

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

	dialTimeout         = 10 * time.Second
	headerTimeout       = 30 * time.Second
	listTimeout         = 2 * time.Minute
	downloadTimeout     = 15 * time.Minute
	downloadIdleTimeout = 30 * time.Second
	maxReleasePages     = 10
	maxRedirects        = 10
	lockWait            = 2 * time.Minute
	smokeTimeout        = 10 * time.Second
	lockPoll            = 100 * time.Millisecond

	defaultExecutableMode = os.FileMode(0o755)
	maxErrorBodyBytes     = 4 << 10
)
