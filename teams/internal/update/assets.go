package update

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

type Asset struct {
	Name string
	URL  string
}

type Release struct {
	Version string
	Tag     string
	URL     string
	Assets  []Asset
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

func parseChecksum(manifest []byte, assetName string) ([]byte, error) {
	scanner := bufio.NewScanner(bytes.NewReader(manifest))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		if name != assetName {
			continue
		}
		sum, err := hex.DecodeString(fields[0])
		if err != nil || len(sum) != sha256.Size {
			return nil, fmt.Errorf("invalid sha256 checksum for %s", assetName)
		}
		return sum, nil
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read checksums: %w", err)
	}
	return nil, fmt.Errorf("checksum for %s not found", assetName)
}

func verifyChecksum(data, expected []byte) error {
	actual := sha256.Sum256(data)
	if subtle.ConstantTimeCompare(actual[:], expected) != 1 {
		return fmt.Errorf("checksum mismatch")
	}
	return nil
}

func extractBinary(archive []byte) ([]byte, error) {
	reader, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, fmt.Errorf("read archive: %w", err)
	}
	defer reader.Close()
	tarReader := tar.NewReader(reader)
	for {
		header, err := tarReader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read archive: %w", err)
		}
		name := strings.TrimPrefix(filepath.ToSlash(header.Name), "./")
		if name != binaryName {
			continue
		}
		if header.Typeflag != tar.TypeReg && header.Typeflag != 0 {
			return nil, fmt.Errorf("archive entry %q is not a regular file", header.Name)
		}
		if header.Size < 0 || header.Size > maxBinarySize {
			return nil, fmt.Errorf("archive binary exceeds %d bytes", maxBinarySize)
		}
		data, err := io.ReadAll(io.LimitReader(tarReader, maxBinarySize+1))
		if err != nil {
			return nil, fmt.Errorf("read archive binary: %w", err)
		}
		if int64(len(data)) > maxBinarySize {
			return nil, fmt.Errorf("archive binary exceeds %d bytes", maxBinarySize)
		}
		if len(data) == 0 {
			return nil, errors.New("archive binary is empty")
		}
		return data, nil
	}
	return nil, fmt.Errorf("binary %q not found in archive", binaryName)
}
