package main

import (
	"testing"
	"time"
)

func TestParseWhen(t *testing.T) {
	location, err := time.LoadLocation("Europe/Lisbon")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 22, 15, 30, 0, 0, location)
	today, err := parseWhen("today", location, now)
	if err != nil || today.Hour() != 0 || today.Day() != 22 {
		t.Fatalf("today: %v %v", today, err)
	}
	tomorrow, err := parseWhen("tomorrow", location, now)
	if err != nil || tomorrow.Day() != 23 || tomorrow.Hour() != 0 {
		t.Fatalf("tomorrow: %v %v", tomorrow, err)
	}
	day, err := parseWhen("2026-12-25", location, now)
	if err != nil || day.Day() != 25 {
		t.Fatalf("date: %v %v", day, err)
	}
	stamp, err := parseWhen("2026-12-25 09:45", location, now)
	if err != nil || stamp.Hour() != 9 || stamp.Minute() != 45 {
		t.Fatalf("stamp: %v %v", stamp, err)
	}
	exact, err := parseWhen("2026-12-25T09:45:00Z", location, now)
	if err != nil || exact.UTC().Hour() != 9 {
		t.Fatalf("rfc3339: %v %v", exact, err)
	}
	if _, err := parseWhen("nonsense", location, now); err == nil {
		t.Fatal("expected parse error")
	}
}

func TestResolveConversationArgument(t *testing.T) {
	raw := "19:abc@thread.tacv2"
	if got := resolveConversationArgument(raw); got != raw {
		t.Fatalf("raw changed: %q", got)
	}
	link := "https://teams.microsoft.com/l/message/19%3Aabc%40thread.tacv2/1766400000000?context=%7B%7D"
	if got := resolveConversationArgument(link); got != raw {
		t.Fatalf("link resolved to %q", got)
	}
}

func TestOneLineAndClockPart(t *testing.T) {
	if got := oneLine("a\n b\tc", 10); got != "a b c" {
		t.Fatalf("oneLine: %q", got)
	}
	if got := oneLine("abcdefghijkl", 5); got != "abcd…" {
		t.Fatalf("oneLine trim: %q", got)
	}
	if got := clockPart("2026-12-22T09:30:00"); got != "09:30" {
		t.Fatalf("clockPart: %q", got)
	}
	if got := shortGraphTime("2026-12-22T09:30:00.0000000"); got != "2026-12-22 09:30" {
		t.Fatalf("shortGraphTime: %q", got)
	}
}

func TestReorderFlags(t *testing.T) {
	got := reorderFlags([]string{"19:abc@thread.tacv2", "-n", "5", "--json", "--thread", "root"}, map[string]bool{"n": true, "thread": true})
	want := []string{"-n", "5", "--json", "--thread", "root", "19:abc@thread.tacv2"}
	if len(got) != len(want) {
		t.Fatalf("reorderFlags length: %q", got)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("reorderFlags[%d] = %q, want %q", index, got[index], want[index])
		}
	}
	got = reorderFlags([]string{"finance", "--json"}, nil)
	if len(got) != 2 || got[0] != "--json" || got[1] != "finance" {
		t.Fatalf("reorderFlags channel: %q", got)
	}
}
