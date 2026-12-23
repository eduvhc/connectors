//go:build unix

package command_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/eduvhc/connectors/kit/command"
)

func TestOutputTimeoutKillsGrandchildHoldingPipe(t *testing.T) {
	started := time.Now()
	_, err := command.Output(context.Background(), command.Command{Path: "/bin/sh", Args: []string{"-c", "sleep 30 & sleep 30"}, Timeout: 200 * time.Millisecond})
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("err = %v", err)
	}
	if elapsed := time.Since(started); elapsed > 1500*time.Millisecond {
		t.Fatalf("took %s", elapsed)
	}
}

func TestOutputStopsCommandOverLimit(t *testing.T) {
	started := time.Now()
	_, err := command.Output(context.Background(), command.Command{Path: "/bin/sh", Args: []string{"-c", "yes; sleep 30"}, MaxOutput: 100, Timeout: 20 * time.Second})
	if !errors.Is(err, command.ErrOutputTooLarge) {
		t.Fatalf("err = %v", err)
	}
	if elapsed := time.Since(started); elapsed > 3*time.Second {
		t.Fatalf("took %s", elapsed)
	}
}

func TestOutputReportsParentCancelNotTimeout(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	_, err := command.Output(ctx, command.Command{Path: "/bin/sh", Args: []string{"-c", "sleep 30"}})
	if !errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "timed out") {
		t.Fatalf("err = %v", err)
	}
}

func TestOutputSuccessIsNotATimeout(t *testing.T) {
	out, err := command.Output(context.Background(), command.Command{Path: "/bin/sh", Args: []string{"-c", "printf ok"}, Timeout: 5 * time.Second})
	if err != nil || string(out) != "ok" {
		t.Fatalf("out = %q, err = %v", out, err)
	}
}
