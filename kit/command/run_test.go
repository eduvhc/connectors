package command_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/eduvhc/connectors/kit/command"
)

func TestOutputRunsWithoutShellAndCleanEnv(t *testing.T) {
	out, err := command.Output(context.Background(), command.Command{Path: "/bin/sh", Args: []string{"-c", `printf '%s|%s' "$1" "$HOME"`, "x", "a b;c"}})
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "a b;c|" {
		t.Fatalf("output = %q", out)
	}
}

func TestOutputRejectsRelativePath(t *testing.T) {
	if _, err := command.Output(context.Background(), command.Command{Path: "sh"}); err == nil {
		t.Fatal("relative path accepted")
	}
}

func TestOutputLimitTimeoutAndRedactedError(t *testing.T) {
	_, err := command.Output(context.Background(), command.Command{Path: "/bin/sh", Args: []string{"-c", "yes | head -c 100"}, MaxOutput: 10})
	if !errors.Is(err, command.ErrOutputTooLarge) {
		t.Fatalf("limit err = %v", err)
	}
	_, err = command.Output(context.Background(), command.Command{Path: "/bin/sh", Args: []string{"-c", "sleep 5"}, Timeout: 50 * time.Millisecond})
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("timeout err = %v", err)
	}
	_, err = command.Output(context.Background(), command.Command{Path: "/bin/sh", Args: []string{"-c", "echo 'refresh failed: Bearer ya29.abcdefghijklmnop' >&2; exit 3"}})
	var failed *command.Error
	if !errors.As(err, &failed) || failed.ExitCode != 3 || strings.Contains(failed.Stderr, "ya29") || !strings.Contains(failed.Stderr, "refresh failed") {
		t.Fatalf("error = %#v", err)
	}
}
