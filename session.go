package teams

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type AuthError struct {
	Reason    string
	Permanent bool
}

func (e *AuthError) Error() string {
	return e.Reason
}

type APIError struct {
	Status  int
	Body    string
	Payload map[string]any
}

func (e *APIError) Error() string {
	if e.Status == 0 {
		return "request failed: " + e.Body
	}
	if code, _ := e.Payload["error"].(string); code != "" {
		return fmt.Sprintf("HTTP %d: %s", e.Status, code)
	}
	if outer, ok := e.Payload["error"].(map[string]any); ok {
		if code, _ := outer["code"].(string); code != "" {
			return fmt.Sprintf("HTTP %d: %s", e.Status, code)
		}
	}
	return fmt.Sprintf("HTTP %d", e.Status)
}

func newAPIError(status int, body []byte) *APIError {
	var payload map[string]any
	if json.Unmarshal(body, &payload) != nil {
		payload = nil
	}
	return &APIError{Status: status, Body: string(body), Payload: payload}
}

type CachedToken struct {
	AccessToken string  `json:"access_token"`
	ExpiresAt   float64 `json:"expires_at"`
}

type CachedSkypeSession struct {
	SkypeToken string  `json:"skype_token"`
	ExpiresAt  float64 `json:"expires_at"`
	Region     string  `json:"region,omitempty"`
	ChatBase   string  `json:"chat_service,omitempty"`
}

type TokenDocument struct {
	RefreshToken   string                 `json:"refresh_token,omitempty"`
	User           string                 `json:"user,omitempty"`
	Obtained       string                 `json:"obtained,omitempty"`
	ClientID       string                 `json:"client_id,omitempty"`
	AudienceTokens map[string]CachedToken `json:"audience_tokens,omitempty"`
	SkypeSession   *CachedSkypeSession    `json:"skype_session,omitempty"`
}

type Session struct {
	cfg        Config
	httpClient *http.Client
}

func NewSession(cfg Config) *Session {
	cfg = cfg.withDefaults()
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{
			Timeout: 30 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	return &Session{cfg: cfg, httpClient: client}
}

func (s *Session) ensureDataDir() error {
	if err := os.MkdirAll(s.cfg.DataDir, 0o700); err != nil {
		return err
	}
	return os.Chmod(s.cfg.DataDir, 0o700)
}

func (s *Session) tokenPath() string {
	return filepath.Join(s.cfg.DataDir, "token.json")
}

func (s *Session) lock() (*os.File, error) {
	if err := s.ensureDataDir(); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(filepath.Join(s.cfg.DataDir, "token.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

func unlock(file *os.File) {
	_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
	_ = file.Close()
}

func (s *Session) loadToken() TokenDocument {
	var doc TokenDocument
	data, err := os.ReadFile(s.tokenPath())
	if err == nil {
		if json.Unmarshal(data, &doc) != nil {
			doc = TokenDocument{}
		}
	}
	if doc.RefreshToken != "" {
		return doc
	}
	if seed := s.credentialsToken(); seed.RefreshToken != "" {
		return seed
	}
	return doc
}

func (s *Session) credentialsToken() TokenDocument {
	raw := strings.TrimSpace(s.cfg.Credentials)
	if path := s.cfg.CredentialsFile; path != "" {
		if data, err := os.ReadFile(path); err == nil {
			raw = strings.TrimSpace(string(data))
		}
	} else if raw != "" {
		if info, err := os.Stat(raw); err == nil && !info.IsDir() {
			if data, err := os.ReadFile(raw); err == nil {
				raw = strings.TrimSpace(string(data))
			}
		}
	}
	if raw == "" {
		return TokenDocument{}
	}
	var doc TokenDocument
	if strings.HasPrefix(raw, "{") {
		if json.Unmarshal([]byte(raw), &doc) != nil {
			return TokenDocument{}
		}
	} else {
		doc.RefreshToken = raw
	}
	if doc.RefreshToken == "" {
		return TokenDocument{}
	}
	doc.AudienceTokens = nil
	doc.SkypeSession = nil
	return doc
}

func (s *Session) saveToken(doc TokenDocument) error {
	if err := s.ensureDataDir(); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')
	target := s.tokenPath()
	temporary := target + ".new"
	file, err := os.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := file.Write(encoded); err != nil {
		file.Close()
		return err
	}
	if err := file.Chmod(0o600); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(temporary, target)
}

func (s *Session) updateToken(update func(*TokenDocument) error) error {
	lock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock(lock)
	doc := s.loadToken()
	if err := update(&doc); err != nil {
		return err
	}
	return s.saveToken(doc)
}

func (s *Session) client() *http.Client {
	return s.httpClient
}

func (s *Session) request(ctx context.Context, method, target string, headers map[string]string, body []byte) (int, http.Header, []byte, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return 0, nil, nil, err
	}
	req.Header.Set("User-Agent", s.cfg.UserAgent)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Language", s.cfg.AcceptLanguage)
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	response, err := s.client().Do(req)
	if err != nil {
		return 0, nil, nil, &APIError{Status: 0, Body: err.Error()}
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, s.cfg.MaxResponseBytes))
	return response.StatusCode, response.Header, data, err
}

func scopeFor(resource string) string {
	return resource + "/.default openid profile offline_access"
}

func tokenExpiry(now time.Time, expiresIn int64, fallback time.Duration) float64 {
	if expiresIn <= 0 {
		return float64(now.Add(fallback).Unix())
	}
	return float64(now.Unix() + expiresIn)
}

func (s *Session) accessToken(ctx context.Context, resource string) (string, error) {
	lock, err := s.lock()
	if err != nil {
		return "", err
	}
	defer unlock(lock)
	doc := s.loadToken()
	if doc.RefreshToken == "" {
		return "", &AuthError{Reason: "Teams is not signed in: run 'teams login' with the same TEAMS_DATA_DIR"}
	}
	now := s.cfg.Now()
	if token, ok := doc.AudienceTokens[resource]; ok && token.AccessToken != "" && token.ExpiresAt > float64(now.Unix()+DefaultMargin) {
		return token.AccessToken, nil
	}
	clientID := doc.ClientID
	if clientID == "" {
		clientID = s.cfg.ClientID
	}
	form := url.Values{}
	form.Set("client_id", clientID)
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", doc.RefreshToken)
	form.Set("scope", scopeFor(resource))
	status, body, err := s.postForm(ctx, s.cfg.TokenURL, form)
	if err != nil {
		return "", err
	}
	if status < 200 || status >= 300 {
		apiErr := newAPIError(status, body)
		code, _ := apiErr.Payload["error"].(string)
		if (status == 400 || status == 401) && (code == "invalid_grant" || code == "interaction_required" || code == "consent_required" || code == "login_required") {
			description, _ := apiErr.Payload["error_description"].(string)
			description = strings.Split(description, "\r\n")[0]
			if description == "" {
				description = code
			}
			return "", &AuthError{Reason: fmt.Sprintf("Teams sign-in expired or was revoked (%s): run 'teams login'", description), Permanent: true}
		}
		return "", apiErr
	}
	var response tokenResponse
	if err := json.Unmarshal(body, &response); err != nil || response.AccessToken == "" {
		return "", &APIError{Status: status, Body: "unreadable token response"}
	}
	if response.RefreshToken != "" {
		doc.RefreshToken = response.RefreshToken
	}
	if doc.ClientID == "" {
		doc.ClientID = clientID
	}
	if doc.AudienceTokens == nil {
		doc.AudienceTokens = map[string]CachedToken{}
	}
	doc.AudienceTokens[resource] = CachedToken{
		AccessToken: response.AccessToken,
		ExpiresAt:   tokenExpiry(now, response.ExpiresIn, time.Hour),
	}
	if err := s.saveToken(doc); err != nil {
		return "", err
	}
	return response.AccessToken, nil
}

type skypeSession struct {
	SkypeToken string
	Region     string
	ChatBase   string
}

func (s *Session) cachedSkypeSession() *skypeSession {
	doc := s.loadToken()
	if doc.SkypeSession == nil || doc.SkypeSession.SkypeToken == "" || doc.SkypeSession.ChatBase == "" {
		return nil
	}
	if doc.SkypeSession.ExpiresAt <= float64(s.cfg.Now().Unix()+DefaultMargin) {
		return nil
	}
	return &skypeSession{
		SkypeToken: doc.SkypeSession.SkypeToken,
		Region:     doc.SkypeSession.Region,
		ChatBase:   doc.SkypeSession.ChatBase,
	}
}

func (s *Session) skypeSession(ctx context.Context) (*skypeSession, error) {
	if cached := s.cachedSkypeSession(); cached != nil {
		return cached, nil
	}
	spacesToken, err := s.accessToken(ctx, AudienceSpaces)
	if err != nil {
		return nil, err
	}
	headers := map[string]string{"Authorization": "Bearer " + spacesToken, "Content-Type": "application/json"}
	status, _, body, err := s.request(ctx, http.MethodPost, s.cfg.AuthzURL, headers, []byte("{}"))
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, newAPIError(status, body)
	}
	var response struct {
		Tokens struct {
			SkypeToken string `json:"skypeToken"`
			ExpiresIn  int64  `json:"expiresIn"`
		} `json:"tokens"`
		Region     string                     `json:"region"`
		RegionGTMs map[string]json.RawMessage `json:"regionGtms"`
	}
	if err := json.Unmarshal(body, &response); err != nil || response.Tokens.SkypeToken == "" {
		return nil, &APIError{Status: status, Body: "unreadable authz response"}
	}
	var chatBase string
	if raw, ok := response.RegionGTMs["chatService"]; ok {
		_ = json.Unmarshal(raw, &chatBase)
	}
	if chatBase == "" {
		return nil, &APIError{Status: status, Body: "authz did not include chatService"}
	}
	now := s.cfg.Now()
	session := &skypeSession{
		SkypeToken: response.Tokens.SkypeToken,
		Region:     response.Region,
		ChatBase:   strings.TrimRight(chatBase, "/"),
	}
	err = s.updateToken(func(doc *TokenDocument) error {
		doc.SkypeSession = &CachedSkypeSession{
			SkypeToken: session.SkypeToken,
			ExpiresAt:  tokenExpiry(now, response.Tokens.ExpiresIn, 45*time.Minute),
			Region:     session.Region,
			ChatBase:   session.ChatBase,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return session, nil
}

func (s *Session) graphGet(ctx context.Context, target string) ([]byte, error) {
	token, err := s.accessToken(ctx, AudienceGraph)
	if err != nil {
		return nil, err
	}
	headers := map[string]string{
		"Authorization": "Bearer " + token,
		"Prefer":        fmt.Sprintf(`outlook.timezone="%s"`, s.cfg.TimeZone),
	}
	return s.getWithRetry(ctx, target, headers)
}

func (s *Session) getWithRetry(ctx context.Context, target string, headers map[string]string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		status, responseHeaders, body, err := s.request(ctx, http.MethodGet, target, headers, nil)
		if err == nil && status >= 200 && status < 300 {
			return body, nil
		}
		if err != nil {
			lastErr = err
		} else {
			lastErr = newAPIError(status, body)
		}
		if attempt == 2 || !isRetryable(lastErr) {
			return nil, lastErr
		}
		s.cfg.Sleep(retryDelay(responseHeaders.Get("Retry-After"), attempt))
	}
	return nil, lastErr
}

func isRetryable(err error) bool {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.Status == 0 || apiErr.Status == http.StatusTooManyRequests || apiErr.Status >= 500
	}
	return false
}

func retryDelay(header string, attempt int) time.Duration {
	if header != "" {
		if seconds, err := strconv.Atoi(header); err == nil && seconds >= 0 {
			return time.Duration(min(seconds, 30)) * time.Second
		}
		if parsed, err := http.ParseTime(header); err == nil {
			if delay := time.Until(parsed); delay > 0 && delay <= 30*time.Second {
				return delay
			}
		}
	}
	return time.Duration(500*(attempt+1)) * time.Millisecond
}
