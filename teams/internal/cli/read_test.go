package cli

import "testing"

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

func TestClockPart(t *testing.T) {
	if got := clockPart("2026-12-22T09:30:00"); got != "09:30" {
		t.Fatalf("clockPart: %q", got)
	}
	if got := shortGraphTime("2026-12-22T09:30:00.0000000"); got != "2026-12-22 09:30" {
		t.Fatalf("shortGraphTime: %q", got)
	}
}
