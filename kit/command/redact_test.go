package command_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/eduvhc/connectors/kit/command"
)

func TestRedactForms(t *testing.T) {
	for _, input := range []string{
		"Authorization: Basic dXNlcjpwYXNzd29yZA==",
		"GET /x?api_key=abcdef123456&y=1",
		"password=hunter2hunter2",
		"token=abcdefghij12345",
		`{"password": "s3cretvalue"}`,
	} {
		got := command.Redact(input)
		for _, leak := range []string{"dXNlcjpwYXNzd29yZA", "abcdef123456", "hunter2", "abcdefghij", "s3cretvalue"} {
			if strings.Contains(got, leak) {
				t.Fatalf("Redact(%q) = %q leaks %q", input, got, leak)
			}
		}
	}
}

func TestRedactCutsOnRuneBoundary(t *testing.T) {
	got := command.Redact(strings.Repeat("é", 400))
	if !utf8.ValidString(got) {
		t.Fatalf("invalid UTF-8: %q", got)
	}
}
