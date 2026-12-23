package update

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strings"
)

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
