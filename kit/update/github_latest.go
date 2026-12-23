package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

var nextLink = regexp.MustCompile(`<([^>]+)>\s*;[^,]*\brel="?next"?`)

func (g *GitHubSource) Latest(ctx context.Context, accept func(string) bool) (Release, error) {
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	base := strings.TrimRight(g.apiBase, "/")
	next := base + "/repos/" + url.PathEscape(g.owner) + "/" + url.PathEscape(g.repo) + "/releases?per_page=100"
	for page := 0; page < maxReleasePages && next != ""; page++ {
		releases, link, err := g.releasePage(ctx, next)
		if err != nil {
			return Release{}, err
		}
		payload, version, err := newestRelease(releases, g.tagPrefix, accept)
		if err == nil {
			return g.release(payload, version), nil
		}
		if next = link; next != "" && !strings.HasPrefix(next, base+"/") {
			return Release{}, fmt.Errorf("check latest release: unexpected next page %s", next)
		}
	}
	return Release{}, fmt.Errorf("no %s* release found", g.tagPrefix)
}

func (g *GitHubSource) releasePage(ctx context.Context, endpoint string) ([]githubRelease, string, error) {
	request, err := g.request(ctx, endpoint)
	if err != nil {
		return nil, "", fmt.Errorf("check latest release: %w", err)
	}
	request.Header.Set("Accept", githubAccept)
	request.Header.Set("X-GitHub-Api-Version", githubAPIVer)
	if g.token != "" {
		request.Header.Set("Authorization", "Bearer "+g.token)
	}
	response, err := g.client.Do(request)
	if err != nil {
		return nil, "", fmt.Errorf("check latest release: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("check latest release: %w", statusError(response))
	}
	var releases []githubRelease
	if err := json.NewDecoder(io.LimitReader(response.Body, maxReleaseBytes)).Decode(&releases); err != nil {
		return nil, "", fmt.Errorf("read releases: %w", err)
	}
	link := ""
	if match := nextLink.FindStringSubmatch(response.Header.Get("Link")); match != nil {
		link = match[1]
	}
	return releases, link, nil
}

type githubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type githubRelease struct {
	TagName    string        `json:"tag_name"`
	Draft      bool          `json:"draft"`
	Prerelease bool          `json:"prerelease"`
	HTMLURL    string        `json:"html_url"`
	Assets     []githubAsset `json:"assets"`
}

func (g *GitHubSource) release(payload githubRelease, version string) Release {
	release := Release{Version: version, AssetVersion: strings.TrimPrefix(payload.TagName, g.tagPrefix), Tag: payload.TagName, URL: payload.HTMLURL}
	if release.URL == "" {
		release.URL = fmt.Sprintf("https://github.com/%s/%s/releases/tag/%s", g.owner, g.repo, payload.TagName)
	}
	for _, asset := range payload.Assets {
		release.Assets = append(release.Assets, Asset{Name: asset.Name, URL: asset.BrowserDownloadURL})
	}
	return release
}
