package update

import (
	"context"
	"fmt"
)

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
