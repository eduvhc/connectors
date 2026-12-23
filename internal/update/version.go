package update

import (
	"errors"
	"fmt"
	"strings"

	"golang.org/x/mod/semver"
)

var (
	ErrDevBuild            = errors.New("development build cannot update itself")
	ErrUnsupportedPlatform = errors.New("unsupported platform")
)

func canonicalVersion(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", errors.New("version is required")
	}
	candidate := value
	if !strings.HasPrefix(candidate, "v") {
		candidate = "v" + candidate
	}
	if !semver.IsValid(candidate) {
		return "", fmt.Errorf("invalid version %q", value)
	}
	return strings.TrimPrefix(semver.Canonical(candidate), "v"), nil
}

func currentReleaseVersion(value string) (string, error) {
	version, err := canonicalVersion(value)
	if err != nil {
		return "", fmt.Errorf("%w: %q", ErrDevBuild, value)
	}
	return version, nil
}

func compareVersions(left, right string) (int, error) {
	leftVersion, err := canonicalVersion(left)
	if err != nil {
		return 0, err
	}
	rightVersion, err := canonicalVersion(right)
	if err != nil {
		return 0, err
	}
	return semver.Compare("v"+leftVersion, "v"+rightVersion), nil
}

func supportsPlatform(goos, goarch string) bool {
	switch goos {
	case "darwin", "linux":
		return goarch == "amd64" || goarch == "arm64"
	default:
		return false
	}
}
