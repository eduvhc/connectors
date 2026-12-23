package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type downloadCall struct {
	url   string
	limit int64
}

type fakeSource struct {
	release     Release
	latestErr   error
	files       map[string][]byte
	downloadErr map[string]error
	latestCalls int
	downloads   []downloadCall
}

func (f *fakeSource) Latest(context.Context) (Release, error) {
	f.latestCalls++
	if f.latestErr != nil {
		return Release{}, f.latestErr
	}
	return f.release, nil
}

func (f *fakeSource) Download(_ context.Context, assetURL string, limit int64) ([]byte, error) {
	f.downloads = append(f.downloads, downloadCall{url: assetURL, limit: limit})
	if err := f.downloadErr[assetURL]; err != nil {
		return nil, err
	}
	data, ok := f.files[assetURL]
	if !ok {
		return nil, errors.New("asset not found")
	}
	if limit > 0 && int64(len(data)) > limit {
		return nil, fmt.Errorf("asset exceeds %d bytes", limit)
	}
	return data, nil
}

type fakeInstaller struct {
	target        Target
	resolveErr    error
	replaceErr    error
	resolveCalls  int
	replaceCalls  int
	replaced      []byte
	replaceTarget Target
}

func (f *fakeInstaller) Resolve() (Target, error) {
	f.resolveCalls++
	if f.resolveErr != nil {
		return Target{}, f.resolveErr
	}
	return f.target, nil
}

func (f *fakeInstaller) Replace(target Target, binary []byte) error {
	f.replaceCalls++
	if f.replaceErr != nil {
		return f.replaceErr
	}
	f.replaceTarget = target
	f.replaced = append([]byte(nil), binary...)
	return nil
}

func makeArchive(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	gzipWriter := gzip.NewWriter(&buffer)
	tarWriter := tar.NewWriter(gzipWriter)
	for name, content := range entries {
		body := []byte(content)
		header := &tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}
		if err := tarWriter.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if _, err := tarWriter.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func manifestFor(data []byte, name string) []byte {
	sum := sha256.Sum256(data)
	return []byte(fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), name))
}

func TestVersionNormalizationComparisonAndPlatforms(t *testing.T) {
	for input, want := range map[string]string{
		"0.6.0": "0.6.0", "v0.6.0": "0.6.0", "v1.2": "1.2.0", "v2": "2.0.0", "v1.0.0+build": "1.0.0",
	} {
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
	if comparison, err := compareVersions("0.6.0", "0.7.0"); err != nil || comparison >= 0 {
		t.Fatalf("0.6.0 vs 0.7.0 = %d, %v", comparison, err)
	}
	if comparison, err := compareVersions("v0.7.0", "0.7.0"); err != nil || comparison != 0 {
		t.Fatalf("equal versions = %d, %v", comparison, err)
	}
	if comparison, err := compareVersions("0.7.0-rc.1", "0.7.0"); err != nil || comparison >= 0 {
		t.Fatalf("prerelease comparison = %d, %v", comparison, err)
	}
	if _, err := compareVersions("0.6.0", "bad"); err == nil {
		t.Fatal("expected comparison error")
	}
	if !supportsPlatform("darwin", "arm64") || !supportsPlatform("linux", "amd64") {
		t.Fatal("supported platforms rejected")
	}
	if supportsPlatform("windows", "amd64") || supportsPlatform("darwin", "386") {
		t.Fatal("unsupported platform accepted")
	}
}

func TestAssetNamesChecksumsAndExtraction(t *testing.T) {
	if got := archiveAssetName("0.6.0", "darwin", "arm64"); got != "tms_0.6.0_darwin_arm64.tar.gz" {
		t.Fatalf("archive name = %q", got)
	}
	if got := checksumsAssetName("0.6.0"); got != "tms_0.6.0_checksums.txt" {
		t.Fatalf("checksums name = %q", got)
	}
	release := Release{Version: "0.7.0", Assets: []Asset{{Name: "a", URL: "https://example.test/a"}, {Name: "novalue"}}}
	asset, err := findAsset(release, "a")
	if err != nil || asset.URL != "https://example.test/a" {
		t.Fatalf("findAsset = %+v, %v", asset, err)
	}
	if _, err := findAsset(release, "missing"); err == nil {
		t.Fatal("expected missing asset error")
	}
	if _, err := findAsset(release, "novalue"); err == nil {
		t.Fatal("expected empty URL error")
	}
	expected := sha256.Sum256([]byte("archive"))
	manifest := []byte(fmt.Sprintf("# comment\n%s  *tms_0.7.0_darwin_arm64.tar.gz\n%s  other.tar.gz\n", hex.EncodeToString(expected[:]), strings.Repeat("0", 64)))
	parsed, err := parseChecksum(manifest, "tms_0.7.0_darwin_arm64.tar.gz")
	if err != nil || !bytes.Equal(parsed, expected[:]) {
		t.Fatalf("parseChecksum = %x, %v", parsed, err)
	}
	if _, err := parseChecksum(manifest, "missing.tar.gz"); err == nil {
		t.Fatal("expected missing checksum error")
	}
	if _, err := parseChecksum([]byte("nothex  file"), "file"); err == nil {
		t.Fatal("expected invalid checksum error")
	}
	if _, err := parseChecksum([]byte("abcd  file"), "file"); err == nil {
		t.Fatal("expected short checksum error")
	}
	if err := verifyChecksum([]byte("archive"), expected[:]); err != nil {
		t.Fatalf("verifyChecksum: %v", err)
	}
	if err := verifyChecksum([]byte("tampered"), expected[:]); err == nil {
		t.Fatal("expected checksum mismatch")
	}

	archive := makeArchive(t, map[string]string{
		"LICENSE":   "license",
		"README.md": "readme",
		"tms":       "binary-content",
	})
	binary, err := extractBinary(archive)
	if err != nil || string(binary) != "binary-content" {
		t.Fatalf("extractBinary = %q, %v", binary, err)
	}
	for name, badArchive := range map[string][]byte{
		"missing":   makeArchive(t, map[string]string{"other": "x"}),
		"empty":     makeArchive(t, map[string]string{"tms": ""}),
		"not gzip":  []byte("not gzip"),
		"traversal": makeArchive(t, map[string]string{"../tms": "x"}),
	} {
		if _, err := extractBinary(badArchive); err == nil {
			t.Fatalf("%s archive should fail", name)
		}
	}
	var symlinkBuffer bytes.Buffer
	gzipWriter := gzip.NewWriter(&symlinkBuffer)
	tarWriter := tar.NewWriter(gzipWriter)
	if err := tarWriter.WriteHeader(&tar.Header{Name: "tms", Linkname: "/bin/sh", Typeflag: tar.TypeSymlink}); err != nil {
		t.Fatal(err)
	}
	_ = tarWriter.Close()
	_ = gzipWriter.Close()
	if _, err := extractBinary(symlinkBuffer.Bytes()); err == nil {
		t.Fatal("symlink archive should fail")
	}
}

func TestGitHubSourceLatestAndDownload(t *testing.T) {
	var gotUA, gotAccept, gotVersion string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/eduvhc/connectors/releases":
			gotUA = r.Header.Get("User-Agent")
			gotAccept = r.Header.Get("Accept")
			gotVersion = r.Header.Get("X-GitHub-Api-Version")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"tag_name":"google/v9.0.0","assets":[]},{"tag_name":"teams/v0.9.0","draft":true,"assets":[]},{"tag_name":"teams/v0.8.0-rc.1","prerelease":true,"assets":[]},{"tag_name":"teams/v0.6.5","assets":[]},{"tag_name":"teams/v0.7.0","html_url":"https://github.com/eduvhc/connectors/releases/tag/teams/v0.7.0","assets":[{"name":"tms_0.7.0_darwin_arm64.tar.gz","browser_download_url":"https://example.test/archive"},{"name":"tms_0.7.0_checksums.txt","browser_download_url":"https://example.test/checksums"}]}]`))
		case "/asset":
			if r.Header.Get("Accept") != "application/octet-stream" || r.Header.Get("User-Agent") != "tms/0.6.0" {
				t.Errorf("download headers = %q %q", r.Header.Get("Accept"), r.Header.Get("User-Agent"))
			}
			_, _ = w.Write([]byte("asset-bytes"))
		case "/error":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"API rate limit exceeded"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	source := NewGitHubSource("0.6.0")
	source.apiBase = server.URL
	source.client = server.Client()

	release, err := source.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if gotUA != "tms/0.6.0" || gotAccept != githubAccept || gotVersion != githubAPIVer {
		t.Fatalf("request headers = %q %q %q", gotUA, gotAccept, gotVersion)
	}
	if release.Version != "0.7.0" || release.Tag != "teams/v0.7.0" || release.URL != "https://github.com/eduvhc/connectors/releases/tag/teams/v0.7.0" || len(release.Assets) != 2 {
		t.Fatalf("release = %+v", release)
	}
	data, err := source.Download(context.Background(), server.URL+"/asset", 100)
	if err != nil || string(data) != "asset-bytes" {
		t.Fatalf("download = %q, %v", data, err)
	}
	if _, err := source.Download(context.Background(), server.URL+"/asset", 4); err == nil {
		t.Fatal("expected download size limit error")
	}
	if _, err := source.Download(context.Background(), server.URL+"/error", 100); err == nil || !strings.Contains(err.Error(), "HTTP 403") || !strings.Contains(err.Error(), "rate limit") {
		t.Fatalf("expected status error, got %v", err)
	}
	if _, err := source.Download(context.Background(), server.URL+"/missing", 100); err == nil {
		t.Fatal("expected not found error")
	}

	badTagServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"tag_name":"teams/not-a-version","assets":[]},{"tag_name":"google/v1.0.0","assets":[]}]`))
	}))
	defer badTagServer.Close()
	badSource := NewGitHubSource("0.6.0")
	badSource.apiBase = badTagServer.URL
	badSource.client = badTagServer.Client()
	if _, err := badSource.Latest(context.Background()); err == nil {
		t.Fatal("expected no teams release error")
	}

	fallbackServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"tag_name":"teams/v0.7.0","assets":[]}]`))
	}))
	defer fallbackServer.Close()
	fallbackSource := NewGitHubSource("0.6.0")
	fallbackSource.apiBase = fallbackServer.URL
	fallbackSource.client = fallbackServer.Client()
	fallbackRelease, err := fallbackSource.Latest(context.Background())
	if err != nil || fallbackRelease.URL != "https://github.com/eduvhc/connectors/releases/tag/teams/v0.7.0" {
		t.Fatalf("fallback release = %+v, %v", fallbackRelease, err)
	}
}

func TestFileInstallerDetectResolveAndReplace(t *testing.T) {
	for path, want := range map[string]InstallMethod{
		"/opt/homebrew/Caskroom/tms/0.6.0/tms":                InstallHomebrew,
		"/home/linuxbrew/.linuxbrew/Cellar/tms/0.6.0/bin/tms": InstallHomebrew,
		"/usr/local/bin/tms":                                  InstallDirect,
		"/Users/me/bin/tms":                                   InstallDirect,
	} {
		if got := DetectInstallMethod(path); got != want {
			t.Fatalf("DetectInstallMethod(%q) = %q, want %q", path, got, want)
		}
	}
	directory := t.TempDir()
	realPath := filepath.Join(directory, "tms")
	if err := os.WriteFile(realPath, []byte("old"), 0o750); err != nil {
		t.Fatal(err)
	}
	resolvedRealPath, err := filepath.EvalSymlinks(realPath)
	if err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(directory, "bin-tms")
	if err := os.Symlink(realPath, linkPath); err != nil {
		t.Fatal(err)
	}
	installer := &FileInstaller{Executable: func() (string, error) { return linkPath, nil }}
	target, err := installer.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	if target.Path != resolvedRealPath || target.Method != InstallDirect || target.Mode != 0o750 {
		t.Fatalf("target = %+v", target)
	}
	if err := installer.Replace(target, []byte("new-binary")); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(resolvedRealPath)
	if err != nil || string(content) != "new-binary" {
		t.Fatalf("replaced content = %q, %v", content, err)
	}
	info, err := os.Stat(resolvedRealPath)
	if err != nil || info.Mode().Perm() != 0o750 {
		t.Fatalf("replaced mode = %v, %v", info.Mode().Perm(), err)
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("stale staging files left: %+v", entries)
	}
	if err := installer.Replace(Target{Path: resolvedRealPath, Method: InstallDirect, Mode: 0o755}, nil); err == nil {
		t.Fatal("expected empty binary error")
	}
	if err := installer.Replace(Target{Path: "", Method: InstallDirect}, []byte("x")); err == nil {
		t.Fatal("expected empty path error")
	}
	err = installer.Replace(Target{Path: resolvedRealPath, Method: InstallHomebrew, Mode: 0o755}, []byte("x"))
	var managed *ManagedInstallError
	if !errors.As(err, &managed) || managed.Command != HomebrewUpgradeCommand {
		t.Fatalf("managed replace error = %v", err)
	}
	if err := installer.Replace(Target{Path: filepath.Join(directory, "missing", "tms"), Method: InstallDirect}, []byte("x")); err == nil {
		t.Fatal("expected missing directory error")
	}
	if _, err := (&FileInstaller{Executable: func() (string, error) { return directory, nil }}).Resolve(); err == nil {
		t.Fatal("expected non-regular executable error")
	}
	if _, err := (&FileInstaller{Executable: func() (string, error) { return filepath.Join(directory, "missing"), nil }}).Resolve(); err == nil {
		t.Fatal("expected missing executable error")
	}
}

func TestUpdaterCheckAndUpdate(t *testing.T) {
	binary := []byte("new-binary-payload")
	archive := makeArchive(t, map[string]string{"LICENSE": "license", "tms": string(binary)})
	archiveName := archiveAssetName("0.7.0", "darwin", "arm64")
	source := &fakeSource{
		release: Release{
			Version: "0.7.0",
			Tag:     "v0.7.0",
			URL:     "https://github.com/eduvhc/connectors/releases/tag/teams/v0.7.0",
			Assets: []Asset{
				{Name: checksumsAssetName("0.7.0"), URL: "https://example.test/checksums"},
				{Name: archiveName, URL: "https://example.test/archive"},
			},
		},
		files: map[string][]byte{
			"https://example.test/checksums": manifestFor(archive, archiveName),
			"https://example.test/archive":   archive,
		},
	}
	target := Target{Path: "/tmp/tms", Method: InstallDirect, Mode: 0o755}
	installer := &fakeInstaller{target: target}
	updater := &Updater{version: "0.6.0", goos: "darwin", goarch: "arm64", source: source, installer: installer}

	result, err := updater.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if result.CurrentVersion != "0.6.0" || result.LatestVersion != "0.7.0" || !result.UpdateAvailable || result.Updated || result.InstallMethod != "direct" || result.ReleaseURL == "" {
		t.Fatalf("check result = %+v", result)
	}
	if source.latestCalls != 1 || len(source.downloads) != 0 || installer.replaceCalls != 0 {
		t.Fatalf("check side effects: latest=%d downloads=%d replace=%d", source.latestCalls, len(source.downloads), installer.replaceCalls)
	}

	result, err = updater.Update(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !result.Updated || !result.UpdateAvailable || result.CurrentVersion != "0.6.0" || result.LatestVersion != "0.7.0" {
		t.Fatalf("update result = %+v", result)
	}
	if len(source.downloads) != 2 || source.downloads[0].url != "https://example.test/checksums" || source.downloads[1].url != "https://example.test/archive" {
		t.Fatalf("downloads = %+v", source.downloads)
	}
	if source.downloads[0].limit != maxChecksumSize || source.downloads[1].limit != maxArchiveSize {
		t.Fatalf("download limits = %+v", source.downloads)
	}
	if installer.replaceCalls != 1 || installer.replaceTarget != target || string(installer.replaced) != string(binary) {
		t.Fatalf("replace = calls %d target %+v binary %q", installer.replaceCalls, installer.replaceTarget, installer.replaced)
	}

	source.latestCalls = 0
	source.downloads = nil
	installer.replaceCalls = 0
	updater.version = "0.7.0"
	result, err = updater.Update(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if result.UpdateAvailable || result.Updated || len(source.downloads) != 0 || installer.replaceCalls != 0 {
		t.Fatalf("up-to-date update = %+v downloads=%d replace=%d", result, len(source.downloads), installer.replaceCalls)
	}
	updater.version = "0.8.0"
	result, err = updater.Check(context.Background())
	if err != nil || result.UpdateAvailable {
		t.Fatalf("ahead check = %+v, %v", result, err)
	}
}

func TestUpdaterRefusesDevManagedAndUnsupported(t *testing.T) {
	source := &fakeSource{release: Release{Version: "0.7.0"}}
	installer := &fakeInstaller{target: Target{Path: "/tmp/tms", Method: InstallDirect, Mode: 0o755}}
	updater := &Updater{version: "dev", goos: "darwin", goarch: "arm64", source: source, installer: installer}
	check, err := updater.Check(context.Background())
	if err != nil {
		t.Fatalf("dev check error = %v", err)
	}
	if !check.DevBuild || !check.UpdateAvailable || check.CurrentVersion != "dev" || check.LatestVersion != "0.7.0" || check.InstallMethod != InstallDirect {
		t.Fatalf("dev check = %+v", check)
	}
	if source.latestCalls != 1 || installer.resolveCalls != 1 || installer.replaceCalls != 0 {
		t.Fatalf("dev check calls: source=%d installer=%d replace=%d", source.latestCalls, installer.resolveCalls, installer.replaceCalls)
	}
	source.latestCalls = 0
	installer.resolveCalls = 0
	if _, err := updater.Update(context.Background()); !errors.Is(err, ErrDevBuild) {
		t.Fatalf("dev update error = %v", err)
	}
	if source.latestCalls != 0 || installer.resolveCalls != 0 {
		t.Fatalf("dev update should fail before network and path resolution: source=%d installer=%d", source.latestCalls, installer.resolveCalls)
	}

	updater.version = "0.6.0"
	updater.goos = "windows"
	updater.goarch = "amd64"
	if _, err := updater.Check(context.Background()); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("unsupported check error = %v", err)
	}
	if source.latestCalls != 0 || installer.resolveCalls != 0 {
		t.Fatalf("unsupported platform should fail before network: source=%d installer=%d", source.latestCalls, installer.resolveCalls)
	}

	updater.goos = "darwin"
	installer.target = Target{Path: "/opt/homebrew/Caskroom/tms/0.6.0/tms", Method: InstallHomebrew, Mode: 0o755}
	check, err = updater.Check(context.Background())
	if err != nil || check.InstallMethod != InstallHomebrew || check.UpdateCommand != HomebrewUpgradeCommand || !check.UpdateAvailable {
		t.Fatalf("managed check = %+v, %v", check, err)
	}
	source.latestCalls = 0
	source.downloads = nil
	installer.replaceCalls = 0
	result, err := updater.Update(context.Background())
	var managed *ManagedInstallError
	if !errors.As(err, &managed) || managed.Command != HomebrewUpgradeCommand {
		t.Fatalf("managed update error = %v", err)
	}
	if result.CurrentVersion != "0.6.0" || result.InstallMethod != InstallHomebrew || result.UpdateCommand != HomebrewUpgradeCommand || result.LatestVersion != "" {
		t.Fatalf("managed update result = %+v", result)
	}
	if source.latestCalls != 0 || len(source.downloads) != 0 || installer.replaceCalls != 0 {
		t.Fatalf("managed update should fail before network: latest=%d downloads=%d replace=%d", source.latestCalls, len(source.downloads), installer.replaceCalls)
	}
}

func TestUpdaterVerificationFailuresDoNotReplace(t *testing.T) {
	binary := []byte("new-binary")
	archive := makeArchive(t, map[string]string{"tms": string(binary)})
	archiveName := archiveAssetName("0.7.0", "linux", "amd64")
	newRelease := func(files map[string][]byte, assets ...Asset) *fakeSource {
		if assets == nil {
			assets = []Asset{
				{Name: checksumsAssetName("0.7.0"), URL: "https://example.test/checksums"},
				{Name: archiveName, URL: "https://example.test/archive"},
			}
		}
		return &fakeSource{
			release: Release{Version: "0.7.0", Assets: assets},
			files:   files,
		}
	}
	newUpdater := func(source Source, installer *fakeInstaller) *Updater {
		return &Updater{version: "0.6.0", goos: "linux", goarch: "amd64", source: source, installer: installer}
	}
	target := Target{Path: "/tmp/tms", Method: InstallDirect, Mode: 0o755}

	tests := []struct {
		name          string
		source        *fakeSource
		replaceErr    error
		wantErr       string
		wantDownloads int
	}{
		{
			name: "checksum mismatch",
			source: newRelease(map[string][]byte{
				"https://example.test/checksums": manifestFor([]byte("different"), archiveName),
				"https://example.test/archive":   archive,
			}),
			wantErr:       "checksum mismatch",
			wantDownloads: 2,
		},
		{
			name:          "missing checksums asset",
			source:        newRelease(nil, Asset{Name: archiveName, URL: "https://example.test/archive"}),
			wantErr:       "no",
			wantDownloads: 0,
		},
		{
			name:          "missing archive asset",
			source:        newRelease(nil, Asset{Name: checksumsAssetName("0.7.0"), URL: "https://example.test/checksums"}),
			wantErr:       "no",
			wantDownloads: 0,
		},
		{
			name: "checksum entry missing",
			source: newRelease(map[string][]byte{
				"https://example.test/checksums": manifestFor(archive, "other.tar.gz"),
				"https://example.test/archive":   archive,
			}),
			wantErr:       "not found",
			wantDownloads: 1,
		},
		{
			name: "invalid archive",
			source: newRelease(map[string][]byte{
				"https://example.test/checksums": manifestFor([]byte("not-a-tar"), archiveName),
				"https://example.test/archive":   []byte("not-a-tar"),
			}),
			wantErr:       "read archive",
			wantDownloads: 2,
		},
		{
			name: "download failure",
			source: &fakeSource{
				release: Release{Version: "0.7.0", Assets: []Asset{
					{Name: checksumsAssetName("0.7.0"), URL: "https://example.test/checksums"},
					{Name: archiveName, URL: "https://example.test/archive"},
				}},
				downloadErr: map[string]error{"https://example.test/checksums": errors.New("network down")},
			},
			wantErr:       "network down",
			wantDownloads: 1,
		},
		{
			name: "replace failure",
			source: newRelease(map[string][]byte{
				"https://example.test/checksums": manifestFor(archive, archiveName),
				"https://example.test/archive":   archive,
			}),
			replaceErr:    errors.New("disk full"),
			wantErr:       "disk full",
			wantDownloads: 2,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			target := target
			installer := &fakeInstaller{target: target, replaceErr: test.replaceErr}
			updater := newUpdater(test.source, installer)
			_, err := updater.Update(context.Background())
			if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf("error = %v, want contains %q", err, test.wantErr)
			}
			if len(test.source.downloads) != test.wantDownloads {
				t.Fatalf("downloads = %d, want %d", len(test.source.downloads), test.wantDownloads)
			}
			if test.replaceErr == nil && installer.replaceCalls != 0 {
				t.Fatalf("installer should not replace on failure: %d", installer.replaceCalls)
			}
		})
	}

	installer := &fakeInstaller{target: target}
	source := newRelease(nil)
	source.latestErr = errors.New("github unavailable")
	if _, err := newUpdater(source, installer).Check(context.Background()); err == nil || !strings.Contains(err.Error(), "github unavailable") {
		t.Fatalf("latest failure = %v", err)
	}
}
