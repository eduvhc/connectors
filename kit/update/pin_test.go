package update

import "testing"

func TestAcceptUpTo(t *testing.T) {
	cases := []struct {
		max     string
		version string
		want    bool
	}{
		{"", "9.9.9", true},
		{"1", "1.9.9", true},
		{"1", "2.0.0", false},
		{"0.7", "0.7.5", true},
		{"0.7", "0.8.0", false},
		{"0.7", "0.6.9", true},
		{"v1.2", "1.2.0", true},
		{"1.2", "1.3.0", false},
		{"1.2", "garbage", false},
	}
	for _, c := range cases {
		accept, err := acceptUpTo(c.max)
		if err != nil {
			t.Fatal(err)
		}
		if got := accept(c.version); got != c.want {
			t.Fatalf("acceptUpTo(%q)(%q) = %v, want %v", c.max, c.version, got, c.want)
		}
	}
	for _, bad := range []string{"1.2.3", "x", "1.x", "-1"} {
		if _, err := acceptUpTo(bad); err == nil {
			t.Fatalf("expected error for %q", bad)
		}
	}
}

func TestNewestReleaseHonorsPrefixDraftsAndPin(t *testing.T) {
	releases := []githubRelease{
		{TagName: "google/v9.0.0"},
		{TagName: "teams/v0.9.0", Draft: true},
		{TagName: "teams/v0.8.0-rc.1", Prerelease: true},
		{TagName: "teams/not-a-version"},
		{TagName: "teams/v0.6.5"},
		{TagName: "teams/v0.7.0"},
		{TagName: "teams/v1.0.0"},
	}
	_, version, err := newestRelease(releases, "teams/v", nil)
	if err != nil || version != "1.0.0" {
		t.Fatalf("newest = %q, %v", version, err)
	}
	accept, _ := acceptUpTo("0.7")
	_, version, err = newestRelease(releases, "teams/v", accept)
	if err != nil || version != "0.7.0" {
		t.Fatalf("pinned newest = %q, %v", version, err)
	}
	if _, _, err := newestRelease(releases, "other/v", nil); err == nil {
		t.Fatal("expected no release error")
	}
}
