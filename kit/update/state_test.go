package update

import (
	"os"
	"testing"
)

func TestStateRoundTrip(t *testing.T) {
	installer, path := newInstallerAt(t, "")
	target := Target{Path: path}
	if state, err := installer.ReadState(target); err != nil || state.Current != "" {
		t.Fatalf("empty state = %+v, %v", state, err)
	}
	want := State{Current: "0.7.0", Previous: "0.6.0", ReleaseURL: "https://example.test/r"}
	if err := installer.WriteState(target, want); err != nil {
		t.Fatal(err)
	}
	got, err := installer.ReadState(target)
	if err != nil || got.Current != want.Current || got.Previous != want.Previous || got.ReleaseURL != want.ReleaseURL {
		t.Fatalf("state = %+v, %v", got, err)
	}
	if err := os.WriteFile(statePath(target), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := installer.ReadState(target); err == nil {
		t.Fatal("expected corrupt state error")
	}
}
