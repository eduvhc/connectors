package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type GitHubSource struct {
	client      *http.Client
	apiBase     string
	owner       string
	repo        string
	tagPrefix   string
	userAgent   string
	token       string
	allowHTTP   bool
	idleTimeout time.Duration
}

func NewGitHubSource(cfg Config, version string) *GitHubSource {
	owner, repo, _ := strings.Cut(cfg.Repo, "/")
	agent := cfg.Binary
	if version != "" {
		agent += "/" + version
	}
	getenv := cfg.Getenv
	if getenv == nil {
		getenv = osGetenv
	}
	token := strings.TrimSpace(getenv("GITHUB_TOKEN"))
	if token == "" {
		token = strings.TrimSpace(getenv("GH_TOKEN"))
	}
	return &GitHubSource{
		client:      newHTTPClient(),
		apiBase:     defaultAPIBase,
		owner:       owner,
		repo:        repo,
		tagPrefix:   cfg.TagPrefix,
		userAgent:   agent,
		token:       token,
		idleTimeout: downloadIdleTimeout,
	}
}

func (g *GitHubSource) request(ctx context.Context, target string) (*http.Request, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", g.userAgent)
	return request, nil
}

func (g *GitHubSource) secure(target string) error {
	parsed, err := url.Parse(target)
	if err != nil {
		return err
	}
	if parsed.Scheme != "https" && !g.allowHTTP {
		return fmt.Errorf("refusing non-https url %s", parsed.Redacted())
	}
	return nil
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
