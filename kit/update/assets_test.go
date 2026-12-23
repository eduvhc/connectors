package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
)

func TestAssetNamesAndLookup(t *testing.T) {
	if got := archiveAssetName("gmcp", "0.6.0", "darwin", "arm64"); got != "gmcp_0.6.0_darwin_arm64.tar.gz" {
		t.Fatalf("archive name = %q", got)
	}
	if got := checksumsAssetName("gmcp", "0.6.0"); got != "gmcp_0.6.0_checksums.txt" {
		t.Fatalf("checksums name = %q", got)
	}
	release := Release{Version: "0.7.0", Assets: []Asset{{Name: "a", URL: "https://example.test/a"}, {Name: "novalue"}}}
	if asset, err := findAsset(release, "a"); err != nil || asset.URL != "https://example.test/a" {
		t.Fatalf("findAsset = %+v, %v", asset, err)
	}
	if _, err := findAsset(release, "missing"); err == nil {
		t.Fatal("expected missing asset error")
	}
	if _, err := findAsset(release, "novalue"); err == nil {
		t.Fatal("expected empty URL error")
	}
}

func TestChecksums(t *testing.T) {
	expected := sha256.Sum256([]byte("archive"))
	manifest := []byte(fmt.Sprintf("# comment\n%s  *a.tar.gz\n%s  other.tar.gz\n", hex.EncodeToString(expected[:]), strings.Repeat("0", 64)))
	parsed, err := parseChecksum(manifest, "a.tar.gz")
	if err != nil || !bytes.Equal(parsed, expected[:]) {
		t.Fatalf("parseChecksum = %x, %v", parsed, err)
	}
	for name, input := range map[string][]byte{"missing": manifest, "not hex": []byte("nothex  file"), "short": []byte("abcd  file")} {
		asset := "file"
		if name == "missing" {
			asset = "missing.tar.gz"
		}
		if _, err := parseChecksum(input, asset); err == nil {
			t.Fatalf("%s should fail", name)
		}
	}
	if err := verifyChecksum([]byte("archive"), expected[:]); err != nil {
		t.Fatal(err)
	}
	if err := verifyChecksum([]byte("tampered"), expected[:]); err == nil {
		t.Fatal("expected mismatch")
	}
}

func TestExtractBinary(t *testing.T) {
	archive := makeArchive(t, map[string]string{"LICENSE": "license", "tms": "binary-content"})
	binary, err := extractBinary(archive, "tms")
	if err != nil || string(binary) != "binary-content" {
		t.Fatalf("extractBinary = %q, %v", binary, err)
	}
	if _, err := extractBinary(archive, "gmcp"); err == nil {
		t.Fatal("another program's binary must not be found")
	}
	for name, bad := range map[string][]byte{
		"missing":   makeArchive(t, map[string]string{"other": "x"}),
		"empty":     makeArchive(t, map[string]string{"tms": ""}),
		"not gzip":  []byte("not gzip"),
		"traversal": makeArchive(t, map[string]string{"../tms": "x"}),
	} {
		if _, err := extractBinary(bad, "tms"); err == nil {
			t.Fatalf("%s archive should fail", name)
		}
	}
	var buffer bytes.Buffer
	gzipWriter := gzip.NewWriter(&buffer)
	tarWriter := tar.NewWriter(gzipWriter)
	if err := tarWriter.WriteHeader(&tar.Header{Name: "tms", Linkname: "/bin/sh", Typeflag: tar.TypeSymlink}); err != nil {
		t.Fatal(err)
	}
	_ = tarWriter.Close()
	_ = gzipWriter.Close()
	if _, err := extractBinary(buffer.Bytes(), "tms"); err == nil {
		t.Fatal("symlink archive should fail")
	}
}
