package update

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSmokeTestRunsTheStagedBinary(t *testing.T) {
	dir := t.TempDir()
	if err := smokeTest(context.Background(), dir, []byte("#!/bin/sh\necho \"$1\" | grep -q -- --version\n"), []string{"--version"}); err != nil {
		t.Fatal(err)
	}
	if err := smokeTest(context.Background(), dir, []byte("#!/bin/sh\nexit 3\n"), []string{"--version"}); err == nil {
		t.Fatal("a failing binary must be refused")
	}
	if err := smokeTest(context.Background(), dir, []byte("not executable"), []string{"--version"}); err == nil {
		t.Fatal("an unrunnable binary must be refused")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("staged files left behind: %v", entries)
	}
}

func TestApplyRefusesABinaryThatFailsItsSmokeTest(t *testing.T) {
	source := releaseWith(t, []byte("new-binary"))
	installer := directInstaller()
	u := newTestUpdater("0.6.0", source, installer)
	u.smoke = func(_ context.Context, binary []byte, args []string) error {
		if string(binary) != "new-binary" || len(args) != 1 || args[0] != "--version" {
			t.Errorf("smoke args = %q %q", binary, args)
		}
		return errors.New("crashed")
	}
	if _, err := u.Apply(context.Background()); err == nil || installer.replaceCalls != 0 || len(installer.written) != 0 {
		t.Fatalf("apply error = %v", err)
	}
	u.cfg.SmokeArgs = []string{}
	if _, err := u.Apply(context.Background()); err != nil || installer.replaceCalls != 1 {
		t.Fatalf("disabled smoke test: %v", err)
	}
}

func TestSmokeTestStagesNextToTheTarget(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new", "bin")
	if err := smokeTest(context.Background(), dir, []byte("#!/bin/sh\nexit 0\n"), []string{"-v"}); err != nil {
		t.Fatal(err)
	}
}
