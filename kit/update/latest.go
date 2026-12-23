package update

import (
	"context"
	"fmt"
)

func (u *Updater) latest(ctx context.Context) (Release, string, error) {
	if err := u.cfg.validate(); err != nil {
		return Release{}, "", err
	}
	accept, err := acceptUpTo(u.cfg.Max)
	if err != nil {
		return Release{}, "", err
	}
	release, err := u.source.Latest(ctx, accept)
	if err != nil {
		return Release{}, "", err
	}
	latest, err := canonicalVersion(release.Version)
	if err != nil {
		return Release{}, "", fmt.Errorf("latest release version %q: %w", release.Version, err)
	}
	return release, latest, nil
}

func (u *Updater) compare(current, latest string, release Release, target Target) (Result, error) {
	comparison, err := compareVersions(current, latest)
	if err != nil {
		return Result{}, err
	}
	result := u.base(current, target)
	result.LatestVersion = latest
	result.UpdateAvailable = comparison < 0
	result.ReleaseURL = release.URL
	return result, nil
}
