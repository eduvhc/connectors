package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestAppVersionHelpAndUnknownCommand(t *testing.T) {
	var out, errBuf bytes.Buffer
	app := NewApp("1.2.3", &out, &errBuf)
	if code := app.Run(context.Background(), []string{"--version"}); code != 0 || strings.TrimSpace(out.String()) != "1.2.3" {
		t.Fatalf("version: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := app.Run(context.Background(), []string{"help"}); code != 0 || !strings.Contains(out.String(), "usage: tms") {
		t.Fatalf("help: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := app.Run(context.Background(), []string{"nope"}); code != 2 || !strings.Contains(errBuf.String(), "usage: tms") {
		t.Fatalf("unknown: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	if out.Len() != 0 {
		t.Fatalf("unknown command wrote to stdout: %q", out.String())
	}
}
