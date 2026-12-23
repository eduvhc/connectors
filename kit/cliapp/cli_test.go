package cliapp

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestWriteJSON(t *testing.T) {
	var buffer bytes.Buffer
	if err := WriteJSON(&buffer, map[string]any{"name": "value", "count": 2}); err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(buffer.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["name"] != "value" || decoded["count"] != float64(2) {
		t.Fatalf("unexpected JSON: %#v", decoded)
	}
	if !bytes.HasSuffix(buffer.Bytes(), []byte("\n")) {
		t.Fatal("JSON output should end in a newline")
	}
}

func TestReorderFlags(t *testing.T) {
	got := ReorderFlags([]string{"19:abc@thread.tacv2", "-n", "5", "--json", "--thread", "root"}, map[string]bool{"n": true, "thread": true})
	want := []string{"-n", "5", "--json", "--thread", "root", "19:abc@thread.tacv2"}
	if len(got) != len(want) {
		t.Fatalf("ReorderFlags length: %q", got)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("ReorderFlags[%d] = %q, want %q", index, got[index], want[index])
		}
	}
	got = ReorderFlags([]string{"Rui", "--json", "--department", "IT"}, map[string]bool{"department": true})
	want = []string{"--json", "--department", "IT", "Rui"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] || got[3] != want[3] {
		t.Fatalf("ReorderFlags department: %q", got)
	}
	got = ReorderFlags([]string{"--department=IT", "--json", "Eduardo"}, map[string]bool{"department": true})
	if len(got) != 3 || got[0] != "--department=IT" || got[1] != "--json" || got[2] != "Eduardo" {
		t.Fatalf("ReorderFlags equals: %q", got)
	}
}

func TestParseWhen(t *testing.T) {
	location, err := time.LoadLocation("Europe/Lisbon")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 22, 15, 30, 0, 0, location)
	today, err := ParseWhen("today", location, now)
	if err != nil || today.Hour() != 0 || today.Day() != 22 {
		t.Fatalf("today: %v %v", today, err)
	}
	tomorrow, err := ParseWhen("tomorrow", location, now)
	if err != nil || tomorrow.Day() != 23 || tomorrow.Hour() != 0 {
		t.Fatalf("tomorrow: %v %v", tomorrow, err)
	}
	day, err := ParseWhen("2026-12-25", location, now)
	if err != nil || day.Day() != 25 {
		t.Fatalf("date: %v %v", day, err)
	}
	stamp, err := ParseWhen("2026-12-25 09:45", location, now)
	if err != nil || stamp.Hour() != 9 || stamp.Minute() != 45 {
		t.Fatalf("stamp: %v %v", stamp, err)
	}
	iso, err := ParseWhen("2026-12-25T09:45", location, now)
	if err != nil || iso.Hour() != 9 || iso.Minute() != 45 {
		t.Fatalf("iso: %v %v", iso, err)
	}
	seconds, err := ParseWhen("2026-12-25 09:45:30", location, now)
	if err != nil || seconds.Second() != 30 {
		t.Fatalf("seconds: %v %v", seconds, err)
	}
	exact, err := ParseWhen("2026-12-25T09:45:00Z", location, now)
	if err != nil || exact.UTC().Hour() != 9 {
		t.Fatalf("rfc3339: %v %v", exact, err)
	}
	if _, err := ParseWhen("nonsense", location, now); err == nil {
		t.Fatal("expected parse error")
	}
}

func TestOneLine(t *testing.T) {
	if got := OneLine("a\n b\tc", 10); got != "a b c" {
		t.Fatalf("OneLine: %q", got)
	}
	if got := OneLine("abcdefghijkl", 5); got != "abcd…" {
		t.Fatalf("OneLine trim: %q", got)
	}
}

func TestWritePrivateFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "secret.json")
	if err := WritePrivateFile(path, []byte("first")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "first" {
		t.Fatalf("content: %q %v", data, err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode: %v %v", info, err)
	}
	parent, err := os.Stat(filepath.Dir(path))
	if err != nil || parent.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode: %v %v", parent, err)
	}
	if err := WritePrivateFile(path, []byte("second")); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(path)
	if err != nil || string(data) != "second" {
		t.Fatalf("replacement: %q %v", data, err)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "secret.json" {
		t.Fatalf("leftover files: %#v", entries)
	}
}

func TestParseWhenUsesLocationForTodayAndTomorrow(t *testing.T) {
	location := time.FixedZone("east", 12*3600)
	now := time.Date(2026, 1, 1, 20, 0, 0, 0, time.UTC)
	today, err := ParseWhen("today", location, now)
	if err != nil || today.Day() != 2 {
		t.Fatalf("today = %v, %v", today, err)
	}
	tomorrow, err := ParseWhen("tomorrow", location, now)
	if err != nil || tomorrow.Day() != 3 {
		t.Fatalf("tomorrow = %v, %v", tomorrow, err)
	}
}

func TestOneLineSmallMax(t *testing.T) {
	for _, max := range []int{-1, 0, 1} {
		got := OneLine("hello world", max)
		if max <= 0 && got != "" {
			t.Fatalf("max %d = %q", max, got)
		}
		if max == 1 && got != "…" {
			t.Fatalf("max 1 = %q", got)
		}
	}
}

func TestReorderFlagsEdgeCases(t *testing.T) {
	values := map[string]bool{"n": true}
	got := ReorderFlags([]string{"a", "-n", "-5", "--", "-x", "b"}, values)
	want := []string{"-n", "-5", "--", "a", "-x", "b"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if got := ReorderFlags([]string{"-n", "1", "-5"}, values); !reflect.DeepEqual(got, []string{"-n", "1", "-5"}) {
		t.Fatalf("negative positional: %v", got)
	}
	if got := ReorderFlags([]string{"a", "-n"}, values); !reflect.DeepEqual(got, []string{"-n", "a"}) {
		t.Fatalf("trailing value flag: %v", got)
	}
}
