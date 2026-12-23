package update

import (
	"context"
	"fmt"
)

func (u *Updater) Apply(ctx context.Context) (Result, error) {
	current, err := currentReleaseVersion(u.version)
	if err != nil {
		return Result{}, err
	}
	target, err := u.resolveTarget()
	if err != nil {
		return Result{}, err
	}
	if err := u.refuse(target); err != nil {
		return u.base(current, target), err
	}
	release, latest, err := u.latest(ctx)
	if err != nil {
		return Result{}, err
	}
	result, err := u.compare(current, latest, release, target)
	if err != nil || !result.UpdateAvailable {
		return result, err
	}
	binary, err := u.fetchBinary(ctx, release, latest)
	if err != nil {
		return Result{}, err
	}
	if err := u.installer.Replace(target, binary); err != nil {
		return Result{}, err
	}
	state := State{Current: latest, Previous: current, UpdatedAt: u.now().UTC(), ReleaseURL: release.URL}
	if err := u.installer.WriteState(target, state); err != nil {
		return Result{}, fmt.Errorf("updated to %s but could not record it: %w", latest, err)
	}
	result.Updated = true
	result.RestartRequired = true
	return result, nil
}

func (u *Updater) fetchBinary(ctx context.Context, release Release, version string) ([]byte, error) {
	if release.AssetVersion != "" {
		version = release.AssetVersion
	}
	archiveName := archiveAssetName(u.cfg.Binary, version, u.goos, u.goarch)
	checksumAsset, err := findAsset(release, checksumsAssetName(u.cfg.Binary, version))
	if err != nil {
		return nil, err
	}
	archiveAsset, err := findAsset(release, archiveName)
	if err != nil {
		return nil, err
	}
	manifest, err := u.source.Download(ctx, checksumAsset.URL, maxChecksumSize)
	if err != nil {
		return nil, fmt.Errorf("download checksums: %w", err)
	}
	expected, err := parseChecksum(manifest, archiveName)
	if err != nil {
		return nil, err
	}
	archive, err := u.source.Download(ctx, archiveAsset.URL, maxArchiveSize)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", archiveName, err)
	}
	if err := verifyChecksum(archive, expected); err != nil {
		return nil, fmt.Errorf("%w for %s", err, archiveName)
	}
	return extractBinary(archive, u.cfg.Binary)
}
