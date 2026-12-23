package update

import (
	"strings"
	"testing"
)

func TestExtractBinaryCapsDecompressedBytesOfSkippedEntries(t *testing.T) {
	previous := maxExpandedSize
	maxExpandedSize = 1 << 20
	t.Cleanup(func() { maxExpandedSize = previous })
	archive := makeArchive(t, map[string]string{"filler": strings.Repeat("x", 4<<20)})
	if _, err := extractBinary(archive, "tms"); err == nil || !strings.Contains(err.Error(), "expands") {
		t.Fatal("a skipped entry must count against the decompression cap")
	}
	small := makeArchive(t, map[string]string{"tms": "bin"})
	if data, err := extractBinary(small, "tms"); err != nil || string(data) != "bin" {
		t.Fatalf("extract = %q, %v", data, err)
	}
}
