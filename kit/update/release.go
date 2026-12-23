package update

import (
	"fmt"
	"strings"
)

type Asset struct {
	Name string
	URL  string
}

type Release struct {
	Version      string
	AssetVersion string
	Tag          string
	URL          string
	Assets       []Asset
}

func findAsset(release Release, name string) (Asset, error) {
	for _, asset := range release.Assets {
		if asset.Name == name {
			if strings.TrimSpace(asset.URL) == "" {
				return Asset{}, fmt.Errorf("release asset %q has no download url", name)
			}
			return asset, nil
		}
	}
	return Asset{}, fmt.Errorf("release %s has no %q asset", release.Version, name)
}

func archiveAssetName(binary, version, goos, goarch string) string {
	return fmt.Sprintf("%s_%s_%s_%s%s", binary, version, goos, goarch, archiveSuffix)
}

func checksumsAssetName(binary, version string) string {
	return fmt.Sprintf("%s_%s%s", binary, version, checksumsSuffix)
}
