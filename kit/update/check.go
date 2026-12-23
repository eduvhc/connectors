package update

import (
	"context"
	"errors"
)

func (u *Updater) Check(ctx context.Context) (Result, error) {
	target, err := u.resolveTarget()
	if err != nil {
		return Result{}, err
	}
	release, latest, err := u.latest(ctx)
	if err != nil {
		return Result{}, err
	}
	current, err := currentReleaseVersion(u.version)
	if errors.Is(err, ErrDevBuild) {
		result := u.base(u.version, target)
		result.LatestVersion = latest
		result.UpdateAvailable = true
		result.ReleaseURL = release.URL
		result.DevBuild = true
		return result, nil
	}
	if err != nil {
		return Result{}, err
	}
	return u.compare(current, latest, release, target)
}
