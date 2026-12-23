package update

import (
	"errors"
	"runtime/debug"
	"testing"
)

func TestVersionNormalizationAndComparison(t *testing.T) {
	for input, want := range map[string]string{"0.6.0": "0.6.0", "v0.6.0": "0.6.0", "v1.2": "1.2.0", "v2": "2.0.0", "v1.0.0+build": "1.0.0"} {
		got, err := canonicalVersion(input)
		if err != nil || got != want {
			t.Fatalf("canonicalVersion(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
	for _, invalid := range []string{"", "dev", "nonsense", "v1.2.3.4"} {
		if _, err := canonicalVersion(invalid); err == nil {
			t.Fatalf("expected invalid version for %q", invalid)
		}
	}
	if _, err := currentReleaseVersion("dev"); !errors.Is(err, ErrDevBuild) {
		t.Fatalf("dev version error = %v", err)
	}
	if order, err := compareVersions("0.6.0", "0.7.0"); err != nil || order >= 0 {
		t.Fatalf("0.6.0 vs 0.7.0 = %d, %v", order, err)
	}
	if order, err := compareVersions("v0.7.0", "0.7.0"); err != nil || order != 0 {
		t.Fatalf("equal versions = %d, %v", order, err)
	}
	if order, err := compareVersions("0.7.0-rc.1", "0.7.0"); err != nil || order >= 0 {
		t.Fatalf("prerelease comparison = %d, %v", order, err)
	}
	if _, err := compareVersions("0.6.0", "bad"); err == nil {
		t.Fatal("expected comparison error")
	}
	if !supportsPlatform("darwin", "arm64") || !supportsPlatform("linux", "amd64") || supportsPlatform("windows", "amd64") || supportsPlatform("darwin", "386") {
		t.Fatal("platform support is wrong")
	}
}

func withBuildInfo(t *testing.T, version string, ok bool) {
	t.Helper()
	previous := readBuildInfo
	readBuildInfo = func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{Main: debug.Module{Version: version}}, ok
	}
	t.Cleanup(func() { readBuildInfo = previous })
}

func TestResolveVersion(t *testing.T) {
	withBuildInfo(t, "v0.9.0", true)
	for input, want := range map[string]string{"": "0.9.0", "dev": "0.9.0", "v1.2.3": "1.2.3", "1.2.3": "1.2.3"} {
		if got := ResolveVersion(input); got != want {
			t.Fatalf("ResolveVersion(%q) = %q, want %q", input, got, want)
		}
	}
	withBuildInfo(t, "(devel)", true)
	if got := ResolveVersion(""); got != "dev" {
		t.Fatalf("devel build = %q", got)
	}
	withBuildInfo(t, "", false)
	if got := ResolveVersion("dev"); got != "dev" {
		t.Fatalf("no build info = %q", got)
	}
}

func TestDevelopmentBuildRefusesApply(t *testing.T) {
	withBuildInfo(t, "(devel)", true)
	source := &fakeSource{release: Release{Version: "0.7.0"}}
	installer := &fakeInstaller{target: Target{Path: "/tmp/tms", Method: InstallDirect}}
	u := newTestUpdater(ResolveVersion(""), source, installer)
	if _, err := u.Apply(t.Context()); !errors.Is(err, ErrDevBuild) {
		t.Fatalf("apply error = %v", err)
	}
	if _, err := u.Rollback(t.Context()); !errors.Is(err, ErrDevBuild) {
		t.Fatalf("rollback error = %v", err)
	}
	if source.latestCalls != 0 || installer.resolveCalls != 0 {
		t.Fatal("dev refusal must come before network and path resolution")
	}
	check, err := u.Check(t.Context())
	if err != nil || !check.DevBuild || check.UpdateAvailable || check.LatestVersion != "0.7.0" {
		t.Fatalf("dev check = %+v, %v", check, err)
	}
}

func TestGoInstallVersionIsUsed(t *testing.T) {
	withBuildInfo(t, "v0.9.0", true)
	u := New(Config{Repo: "eduvhc/connectors", TagPrefix: "teams/v", Binary: "tms", Getenv: func(string) string { return "" }})
	if u.Config().Version != "0.9.0" || u.version != "0.9.0" {
		t.Fatalf("version = %q %q", u.Config().Version, u.version)
	}
}

func TestPseudoAndDirtyVersionsAreDevBuilds(t *testing.T) {
	for _, value := range []string{"0.0.0-20240102030405-0123456789ab", "v0.0.0-20240102030405-0123456789ab", "1.2.4-0.20240102030405-0123456789ab", "0.9.1-0.20240102030405-0123456789ab+dirty", "0.9.0+dirty", "dev"} {
		if _, err := currentReleaseVersion(value); !errors.Is(err, ErrDevBuild) {
			t.Fatalf("%q error = %v", value, err)
		}
	}
	for _, value := range []string{"0.9.0", "v1.2.3-rc.1", "1.0.0+build"} {
		if _, err := currentReleaseVersion(value); err != nil {
			t.Fatalf("%q error = %v", value, err)
		}
	}
}

func TestConfigValidationRejectsEmptyPrefix(t *testing.T) {
	for _, cfg := range []Config{{Repo: "a/b", Binary: "tms"}, {TagPrefix: "v", Binary: "tms"}, {Repo: "ab", TagPrefix: "v", Binary: "tms"}, {Repo: "a/b", TagPrefix: "v"}} {
		if err := cfg.validate(); err == nil {
			t.Fatalf("%+v must be invalid", cfg)
		}
	}
	source := &fakeSource{release: Release{Version: "0.7.0"}}
	u := newTestUpdater("0.6.0", source, directInstaller())
	u.cfg.TagPrefix = ""
	if _, err := u.Check(t.Context()); err == nil || source.latestCalls != 0 {
		t.Fatalf("check error = %v", err)
	}
}

func TestApplyUsesTheTagsExactVersionForAssetNames(t *testing.T) {
	archive := makeArchive(t, map[string]string{"tms": "bin"})
	name := archiveAssetName("tms", "1.2", "linux", "amd64")
	source := &fakeSource{
		release: Release{Version: "1.2.0", AssetVersion: "1.2", Assets: []Asset{
			{Name: checksumsAssetName("tms", "1.2"), URL: "https://example.test/c"},
			{Name: name, URL: "https://example.test/a"},
		}},
		files: map[string][]byte{"https://example.test/c": manifestFor(archive, name), "https://example.test/a": archive},
	}
	result, err := newTestUpdater("1.1.0", source, directInstaller()).Apply(t.Context())
	if err != nil || !result.Updated || result.LatestVersion != "1.2.0" {
		t.Fatalf("apply = %+v, %v", result, err)
	}
}
