package update

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestRollbackReportsVersionsAndSwapsState(t *testing.T) {
	installer := directInstaller()
	installer.state = State{Current: "0.7.0", Previous: "0.6.0", ReleaseURL: "https://example.test/r"}
	u := newTestUpdater("0.7.0", &fakeSource{}, installer)
	result, err := u.Rollback(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !result.RolledBack || !result.RestartRequired || result.CurrentVersion != "0.7.0" || result.RestoredVersion != "0.6.0" || installer.restoreCalls != 1 {
		t.Fatalf("rollback = %+v", result)
	}
	if len(installer.written) != 1 || installer.written[0].Current != "0.6.0" || installer.written[0].Previous != "0.7.0" {
		t.Fatalf("state = %+v", installer.written)
	}
}

func TestRollbackWithoutPreviousIsClear(t *testing.T) {
	installer := directInstaller()
	installer.restoreErr = ErrNoPrevious
	_, err := newTestUpdater("0.7.0", &fakeSource{}, installer).Rollback(context.Background())
	if !errors.Is(err, ErrNoPrevious) || !strings.Contains(err.Error(), "no previous version") {
		t.Fatalf("rollback error = %v", err)
	}
	if len(installer.written) != 0 {
		t.Fatal("state must not change on a failed rollback")
	}
}

func TestRollbackWithoutRecordedVersion(t *testing.T) {
	installer := directInstaller()
	result, err := newTestUpdater("0.7.0", &fakeSource{}, installer).Rollback(context.Background())
	if err != nil || !result.RolledBack || result.RestoredVersion != "" || len(installer.written) != 0 {
		t.Fatalf("rollback = %+v, %v, %+v", result, err, installer.written)
	}
}
