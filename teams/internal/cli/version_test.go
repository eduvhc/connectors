package cli

import "testing"

func TestResolveVersionPrefersLdflags(t *testing.T) {
	for input, want := range map[string]string{
		"0.7.0":   "0.7.0",
		"v0.7.0":  "0.7.0",
		" 1.2.3 ": "1.2.3",
	} {
		if got := ResolveVersion(input); got != want {
			t.Fatalf("ResolveVersion(%q) = %q, want %q", input, got, want)
		}
	}
	if got := ResolveVersion("dev"); got != developmentVersion {
		t.Fatalf("ResolveVersion(dev) = %q", got)
	}
	if got := ResolveVersion(""); got != developmentVersion {
		t.Fatalf("ResolveVersion(empty) = %q", got)
	}
}
