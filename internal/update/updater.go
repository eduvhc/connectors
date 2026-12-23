package update

import (
	"context"
	"fmt"
	"runtime"
)

type Source interface {
	Latest(ctx context.Context) (Release, error)
	Download(ctx context.Context, assetURL string, limit int64) ([]byte, error)
}

type Result struct {
	CurrentVersion  string `json:"currentVersion"`
	LatestVersion   string `json:"latestVersion"`
	UpdateAvailable bool   `json:"updateAvailable"`
	Updated         bool   `json:"updated"`
	ReleaseURL      string `json:"releaseUrl,omitempty"`
	InstallMethod   string `json:"installMethod"`
}

type ManagedInstallError struct {
	Method  InstallMethod
	Command string
}

func (e *ManagedInstallError) Error() string {
	return fmt.Sprintf("installed with %s; update with: %s", e.Method, e.Command)
}

type Updater struct {
	version   string
	goos      string
	goarch    string
	source    Source
	installer Installer
}

func New(version string) *Updater {
	return &Updater{
		version:   version,
		goos:      runtime.GOOS,
		goarch:    runtime.GOARCH,
		source:    NewGitHubSource(version),
		installer: DefaultInstaller(),
	}
}

func (u *Updater) prepare() (string, Target, error) {
	current, err := currentReleaseVersion(u.version)
	if err != nil {
		return "", Target{}, err
	}
	if !supportsPlatform(u.goos, u.goarch) {
		return "", Target{}, fmt.Errorf("%w: %s/%s", ErrUnsupportedPlatform, u.goos, u.goarch)
	}
	target, err := u.installer.Resolve()
	if err != nil {
		return "", Target{}, err
	}
	return current, target, nil
}

func (u *Updater) latest(ctx context.Context) (Release, string, error) {
	release, err := u.source.Latest(ctx)
	if err != nil {
		return Release{}, "", err
	}
	latest, err := canonicalVersion(release.Version)
	if err != nil {
		return Release{}, "", fmt.Errorf("latest release version %q: %w", release.Version, err)
	}
	return release, latest, nil
}

func resultFor(current, latest string, release Release, target Target) (Result, error) {
	comparison, err := compareVersions(current, latest)
	if err != nil {
		return Result{}, err
	}
	return Result{
		CurrentVersion:  current,
		LatestVersion:   latest,
		UpdateAvailable: comparison < 0,
		ReleaseURL:      release.URL,
		InstallMethod:   string(target.Method),
	}, nil
}

func (u *Updater) Check(ctx context.Context) (Result, error) {
	current, target, err := u.prepare()
	if err != nil {
		return Result{}, err
	}
	release, latest, err := u.latest(ctx)
	if err != nil {
		return Result{}, err
	}
	return resultFor(current, latest, release, target)
}

func (u *Updater) Update(ctx context.Context) (Result, error) {
	current, target, err := u.prepare()
	if err != nil {
		return Result{}, err
	}
	if target.Method != InstallDirect {
		return Result{}, &ManagedInstallError{Method: target.Method, Command: HomebrewUpgradeCommand}
	}
	release, latest, err := u.latest(ctx)
	if err != nil {
		return Result{}, err
	}
	result, err := resultFor(current, latest, release, target)
	if err != nil {
		return Result{}, err
	}
	if !result.UpdateAvailable {
		return result, nil
	}
	archiveName := archiveAssetName(latest, u.goos, u.goarch)
	checksumAsset, err := findAsset(release, checksumsAssetName(latest))
	if err != nil {
		return Result{}, err
	}
	archiveAsset, err := findAsset(release, archiveName)
	if err != nil {
		return Result{}, err
	}
	manifest, err := u.source.Download(ctx, checksumAsset.URL, maxChecksumSize)
	if err != nil {
		return Result{}, fmt.Errorf("download checksums: %w", err)
	}
	expected, err := parseChecksum(manifest, archiveName)
	if err != nil {
		return Result{}, err
	}
	archive, err := u.source.Download(ctx, archiveAsset.URL, maxArchiveSize)
	if err != nil {
		return Result{}, fmt.Errorf("download %s: %w", archiveName, err)
	}
	if err := verifyChecksum(archive, expected); err != nil {
		return Result{}, fmt.Errorf("%w for %s", err, archiveName)
	}
	binary, err := extractBinary(archive)
	if err != nil {
		return Result{}, err
	}
	if err := u.installer.Replace(target, binary); err != nil {
		return Result{}, err
	}
	result.Updated = true
	return result, nil
}
