package mcp

import (
	"os"
	"strings"
	"testing"
)

func TestDriveSearchQueryAndRead(t *testing.T) {
	fake, session := newHarness(t, map[string]func(fakeCall) string{
		"drive.files.list": func(fakeCall) string {
			return `{"files":[{"id":"d1","name":"Notas","mimeType":"application/vnd.google-apps.document","modifiedTime":"2026-12-01T10:00:00Z","webViewLink":"https://docs"}]}`
		},
		"drive.files.get": func(fakeCall) string {
			return `{"name":"Notas","mimeType":"application/vnd.google-apps.document","webViewLink":"https://docs"}`
		},
		"drive.files.export": func(c fakeCall) string {
			_ = os.WriteFile(c.Output, []byte("\ufeffLinha um\nLinha dois "+strings.Repeat("y", 100)), 0o600)
			return `{"status":"success"}`
		},
	})
	text, isError := call(t, session, "drive_search", map[string]any{"query": "Rui's notes"})
	if isError {
		t.Fatal(text)
	}
	if q := fake.find("drive.files.list")[0].Params["q"]; q != `(name contains 'Rui\'s notes' or fullText contains 'Rui\'s notes') and trashed = false` {
		t.Fatalf("q = %v", q)
	}
	if out := decode[driveSearchOutput](t, text); len(out.Files) != 1 || out.Files[0].Type != "doc" {
		t.Fatalf("out = %+v", out)
	}
	text, isError = call(t, session, "drive_read", map[string]any{"file_id": "d1", "max_chars": 20})
	if isError {
		t.Fatal(text)
	}
	out := decode[driveReadOutput](t, text)
	if !strings.HasPrefix(out.Text, "Linha um") || !out.Truncated || fake.find("drive.files.export")[0].Params["mimeType"] != "text/plain" {
		t.Fatalf("read = %+v", out)
	}
}
