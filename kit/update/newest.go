package update

import (
	"fmt"
	"strings"
)

func newestRelease(releases []githubRelease, tagPrefix string, accept func(string) bool) (githubRelease, string, error) {
	var newest githubRelease
	newestVersion := ""
	for _, release := range releases {
		if release.Draft || release.Prerelease || !strings.HasPrefix(release.TagName, tagPrefix) {
			continue
		}
		version, err := canonicalVersion(strings.TrimPrefix(release.TagName, tagPrefix))
		if err != nil || (accept != nil && !accept(version)) {
			continue
		}
		if newestVersion == "" {
			newest, newestVersion = release, version
			continue
		}
		if order, err := compareVersions(version, newestVersion); err == nil && order > 0 {
			newest, newestVersion = release, version
		}
	}
	if newestVersion == "" {
		return githubRelease{}, "", fmt.Errorf("no %s* release found", tagPrefix)
	}
	return newest, newestVersion, nil
}
