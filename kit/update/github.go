package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

type GitHubSource struct {
	client    *http.Client
	apiBase   string
	owner     string
	repo      string
	tagPrefix string
	userAgent string
}

func NewGitHubSource(cfg Config, version string) *GitHubSource {
	owner, repo, _ := strings.Cut(cfg.Repo, "/")
	agent := cfg.Binary
	if version != "" {
		agent += "/" + version
	}
	return &GitHubSource{
		client:    &http.Client{Timeout: requestTimeout},
		apiBase:   defaultAPIBase,
		owner:     owner,
		repo:      repo,
		tagPrefix: cfg.TagPrefix,
		userAgent: agent,
	}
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

func (g *GitHubSource) request(ctx context.Context, target string) (*http.Request, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", g.userAgent)
	return request, nil
}

func statusError(response *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(response.Body, maxErrorBodyBytes))
	var payload struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(body, &payload)
	message := strings.TrimSpace(payload.Message)
	if message == "" {
		message = strings.TrimSpace(string(body))
	}
	if message == "" {
		return fmt.Errorf("HTTP %d %s", response.StatusCode, http.StatusText(response.StatusCode))
	}
	return fmt.Errorf("HTTP %d: %s", response.StatusCode, message)
}

func (g *GitHubSource) Latest(ctx context.Context, accept func(string) bool) (Release, error) {
	endpoint := strings.TrimRight(g.apiBase, "/") + "/repos/" + url.PathEscape(g.owner) + "/" + url.PathEscape(g.repo) + "/releases?per_page=100"
	request, err := g.request(ctx, endpoint)
	if err != nil {
		return Release{}, fmt.Errorf("check latest release: %w", err)
	}
	request.Header.Set("Accept", githubAccept)
	request.Header.Set("X-GitHub-Api-Version", githubAPIVer)
	response, err := g.client.Do(request)
	if err != nil {
		return Release{}, fmt.Errorf("check latest release: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("check latest release: %w", statusError(response))
	}
	var releases []githubRelease
	if err := json.NewDecoder(io.LimitReader(response.Body, maxReleaseBytes)).Decode(&releases); err != nil {
		return Release{}, fmt.Errorf("read releases: %w", err)
	}
	payload, version, err := newestRelease(releases, g.tagPrefix, accept)
	if err != nil {
		return Release{}, err
	}
	release := Release{Version: version, AssetVersion: strings.TrimPrefix(payload.TagName, g.tagPrefix), Tag: payload.TagName, URL: payload.HTMLURL}
	if release.URL == "" {
		release.URL = fmt.Sprintf("https://github.com/%s/%s/releases/tag/%s", g.owner, g.repo, payload.TagName)
	}
	for _, asset := range payload.Assets {
		release.Assets = append(release.Assets, Asset{Name: asset.Name, URL: asset.BrowserDownloadURL})
	}
	return release, nil
}

func (g *GitHubSource) Download(ctx context.Context, assetURL string, limit int64) ([]byte, error) {
	if limit <= 0 {
		limit = maxArchiveSize
	}
	request, err := g.request(ctx, assetURL)
	if err != nil {
		return nil, fmt.Errorf("download release asset: %w", err)
	}
	request.Header.Set("Accept", "application/octet-stream")
	response, err := g.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("download release asset: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download release asset: %w", statusError(response))
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("download release asset: %w", err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("release asset exceeds %d bytes", limit)
	}
	return data, nil
}
