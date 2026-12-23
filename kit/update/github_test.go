package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGitHubSourceLatestAndDownload(t *testing.T) {
	var gotUA, gotAccept, gotVersion string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/eduvhc/connectors/releases":
			gotUA, gotAccept, gotVersion = r.Header.Get("User-Agent"), r.Header.Get("Accept"), r.Header.Get("X-GitHub-Api-Version")
			_, _ = w.Write([]byte(`[{"tag_name":"google/v9.0.0"},{"tag_name":"teams/v0.7.0","html_url":"https://github.com/eduvhc/connectors/releases/tag/teams/v0.7.0","assets":[{"name":"tms_0.7.0_checksums.txt","browser_download_url":"https://example.test/checksums"}]}]`))
		case "/asset":
			if r.Header.Get("Accept") != "application/octet-stream" || r.Header.Get("User-Agent") != "tms/0.6.0" {
				t.Errorf("download headers = %q %q", r.Header.Get("Accept"), r.Header.Get("User-Agent"))
			}
			_, _ = w.Write([]byte("asset-bytes"))
		case "/error":
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"API rate limit exceeded"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	source := NewGitHubSource(testConfig(), "0.6.0")
	source.apiBase = server.URL
	source.client = server.Client()
	source.allowHTTP = true

	release, err := source.Latest(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if gotUA != "tms/0.6.0" || gotAccept != githubAccept || gotVersion != githubAPIVer {
		t.Fatalf("request headers = %q %q %q", gotUA, gotAccept, gotVersion)
	}
	if release.Version != "0.7.0" || release.Tag != "teams/v0.7.0" || len(release.Assets) != 1 {
		t.Fatalf("release = %+v", release)
	}
	data, err := source.Download(context.Background(), server.URL+"/asset", 100)
	if err != nil || string(data) != "asset-bytes" {
		t.Fatalf("download = %q, %v", data, err)
	}
	if _, err := source.Download(context.Background(), server.URL+"/asset", 4); err == nil {
		t.Fatal("expected size limit error")
	}
	if _, err := source.Download(context.Background(), server.URL+"/error", 100); err == nil || !strings.Contains(err.Error(), "HTTP 403") || !strings.Contains(err.Error(), "rate limit") {
		t.Fatalf("status error = %v", err)
	}
	if _, err := source.Download(context.Background(), server.URL+"/missing", 100); err == nil {
		t.Fatal("expected not found error")
	}
}

func TestGitHubSourceFallbackURLAndOtherPrefix(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"tag_name":"teams/v0.7.0"},{"tag_name":"google/v1.0.0"}]`))
	}))
	defer server.Close()
	source := NewGitHubSource(testConfig(), "0.6.0")
	source.apiBase, source.client, source.allowHTTP = server.URL, server.Client(), true
	release, err := source.Latest(context.Background(), nil)
	if err != nil || release.URL != "https://github.com/eduvhc/connectors/releases/tag/teams/v0.7.0" {
		t.Fatalf("release = %+v, %v", release, err)
	}
	google := testConfig()
	google.TagPrefix = "google/v"
	other := NewGitHubSource(google, "0.6.0")
	other.apiBase, other.client, other.allowHTTP = server.URL, server.Client(), true
	if release, err := other.Latest(context.Background(), nil); err != nil || release.Version != "1.0.0" {
		t.Fatalf("google release = %+v, %v", release, err)
	}
}
