package update

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testSource(server *httptest.Server) *GitHubSource {
	source := NewGitHubSource(testConfig(), "0.6.0")
	source.apiBase, source.client, source.allowHTTP = server.URL, server.Client(), true
	return source
}

func TestLatestFollowsNextLinksUntilAMatch(t *testing.T) {
	var server *httptest.Server
	pages := 0
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pages++
		if r.URL.Query().Get("page") == "2" {
			_, _ = w.Write([]byte(`[{"tag_name":"teams/v0.7.0"}]`))
			return
		}
		w.Header().Set("Link", fmt.Sprintf(`<%s/repos/eduvhc/connectors/releases?per_page=100&page=2>; rel="next", <%s/last>; rel="last"`, server.URL, server.URL))
		_, _ = w.Write([]byte(`[{"tag_name":"google/v1.0.0"}]`))
	}))
	defer server.Close()
	release, err := testSource(server).Latest(context.Background(), nil)
	if err != nil || release.Version != "0.7.0" || pages != 2 {
		t.Fatalf("release = %+v, %v after %d pages", release, err, pages)
	}
}

func TestLatestStopsAtThePageCap(t *testing.T) {
	var server *httptest.Server
	pages := 0
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pages++
		w.Header().Set("Link", fmt.Sprintf(`<%s/repos/eduvhc/connectors/releases?page=%d>; rel="next"`, server.URL, pages+1))
		_, _ = w.Write([]byte(`[{"tag_name":"google/v1.0.0"}]`))
	}))
	defer server.Close()
	if _, err := testSource(server).Latest(context.Background(), nil); err == nil || pages != maxReleasePages {
		t.Fatalf("error = %v after %d pages", err, pages)
	}
}

func TestLatestRefusesNextLinkToAnotherHost(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Link", `<http://example.invalid/next>; rel="next"`)
		_, _ = w.Write([]byte(`[{"tag_name":"google/v1.0.0"}]`))
	}))
	defer server.Close()
	if _, err := testSource(server).Latest(context.Background(), nil); err == nil || !strings.Contains(err.Error(), "unexpected") {
		t.Fatalf("error = %v", err)
	}
}

func TestTokenIsSentToTheAPIOnly(t *testing.T) {
	var apiAuth, assetAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/asset" {
			assetAuth = r.Header.Get("Authorization")
			return
		}
		apiAuth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`[{"tag_name":"teams/v0.7.0"}]`))
	}))
	defer server.Close()
	cfg := testConfig()
	cfg.Getenv = func(name string) string {
		if name == "GH_TOKEN" {
			return "secret"
		}
		return ""
	}
	source := NewGitHubSource(cfg, "0.6.0")
	source.apiBase, source.client, source.allowHTTP = server.URL, server.Client(), true
	if _, err := source.Latest(context.Background(), nil); err != nil || apiAuth != "Bearer secret" {
		t.Fatalf("api auth = %q, %v", apiAuth, err)
	}
	if _, err := source.Download(context.Background(), server.URL+"/asset", 10); err != nil || assetAuth != "" {
		t.Fatalf("asset auth = %q, %v", assetAuth, err)
	}
}

func TestDownloadRequiresHTTPSAndHTTPSRedirects(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://"+r.Host+"/asset", http.StatusFound)
	}))
	defer server.Close()
	strict := NewGitHubSource(testConfig(), "0.6.0")
	if _, err := strict.Download(context.Background(), server.URL+"/x", 10); err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("plain http download error = %v", err)
	}
	redirected := NewGitHubSource(testConfig(), "0.6.0")
	redirected.allowHTTP = true
	if _, err := redirected.Download(context.Background(), server.URL+"/x", 10); err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("redirect error = %v", err)
	}
}

func TestDownloadFailsWhenTheBodyStalls(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("part"))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()
	source := testSource(server)
	source.idleTimeout = 100 * time.Millisecond
	started := time.Now()
	if _, err := source.Download(context.Background(), server.URL+"/x", 1<<20); err == nil || time.Since(started) > 5*time.Second {
		t.Fatalf("error = %v after %s", err, time.Since(started))
	}
}
