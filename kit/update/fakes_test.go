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
	accepted    func(string) bool
	downloads   []downloadCall
}

func (f *fakeSource) Latest(_ context.Context, accept func(string) bool) (Release, error) {
	f.latestCalls++
	f.accepted = accept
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
	target       Target
	resolveErr   error
	replaceErr   error
	restoreErr   error
	state        State
	written      []State
	resolveCalls int
	replaceCalls int
	restoreCalls int
	replaced     []byte
}

func (f *fakeInstaller) Resolve() (Target, error) {
	f.resolveCalls++
	if f.resolveErr != nil {
		return Target{}, f.resolveErr
	}
	return f.target, nil
}

func (f *fakeInstaller) Replace(_ Target, binary []byte) error {
	f.replaceCalls++
	if f.replaceErr != nil {
		return f.replaceErr
	}
	f.replaced = append([]byte(nil), binary...)
	return nil
}

func (f *fakeInstaller) Restore(Target) error {
	f.restoreCalls++
	return f.restoreErr
}

func (f *fakeInstaller) ReadState(Target) (State, error) { return f.state, nil }

func (f *fakeInstaller) WriteState(_ Target, state State) error {
	f.written = append(f.written, state)
	return nil
}

func testConfig() Config {
	return Config{Repo: "eduvhc/connectors", TagPrefix: "teams/v", Binary: "tms", Version: "0.6.0", Getenv: func(string) string { return "" }}
}

func newTestUpdater(version string, source Source, installer Installer) *Updater {
	cfg := testConfig()
	u := New(cfg, WithSource(source), WithInstaller(installer))
	u.version = version
	u.goos, u.goarch = "linux", "amd64"
	u.smoke = func(context.Context, []byte, []string) error { return nil }
	return u
}

func makeArchive(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	gzipWriter := gzip.NewWriter(&buffer)
	tarWriter := tar.NewWriter(gzipWriter)
	for name, content := range entries {
		body := []byte(content)
		if err := tarWriter.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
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

func releaseWith(t *testing.T, binary []byte) *fakeSource {
	t.Helper()
	archive := makeArchive(t, map[string]string{"tms": string(binary)})
	name := archiveAssetName("tms", "0.7.0", "linux", "amd64")
	return &fakeSource{
		release: Release{Version: "0.7.0", URL: "https://example.test/release", Assets: []Asset{
			{Name: checksumsAssetName("tms", "0.7.0"), URL: "https://example.test/checksums"},
			{Name: name, URL: "https://example.test/archive"},
		}},
		files: map[string][]byte{
			"https://example.test/checksums": manifestFor(archive, name),
			"https://example.test/archive":   archive,
		},
	}
}
