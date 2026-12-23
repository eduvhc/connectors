package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

func extractBinary(archive []byte, binary string) ([]byte, error) {
	reader, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, fmt.Errorf("read archive: %w", err)
	}
	defer reader.Close()
	tarReader := tar.NewReader(&cappedReader{reader: reader, left: maxExpandedSize})
	for {
		header, err := tarReader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read archive: %w", err)
		}
		name := strings.TrimPrefix(filepath.ToSlash(header.Name), "./")
		if name != binary {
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
	return nil, fmt.Errorf("binary %q not found in archive", binary)
}

type cappedReader struct {
	reader io.Reader
	left   int64
}

func (c *cappedReader) Read(p []byte) (int, error) {
	if c.left <= 0 {
		return 0, errors.New("archive expands beyond the size limit")
	}
	if int64(len(p)) > c.left {
		p = p[:c.left]
	}
	count, err := c.reader.Read(p)
	c.left -= int64(count)
	return count, err
}
