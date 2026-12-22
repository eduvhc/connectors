package teams

import (
	"bytes"
	"context"
	"encoding/base64"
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

const (
	DefaultClientID    = "1fec8e78-bce4-4aaf-ab1b-5451cc387264"
	DefaultTenant      = "organizations"
	DefaultUserAgent   = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0 Teams/24295.605.3225.8804/49"
	DefaultAcceptLang  = "en-US,en;q=0.9"
	DefaultMargin      = 300
	DefaultMaxResponse = 16 << 20
	AudienceSpaces     = "https://api.spaces.skype.com"
	AudienceGraph      = "https://graph.microsoft.com"
	defaultGraphBase   = "https://graph.microsoft.com/v1.0"
	defaultAuthzURL    = "https://authsvc.teams.microsoft.com/v1.0/authz"
	defaultTokenBase   = "https://login.microsoftonline.com/%s/oauth2/v2.0/token"
	defaultDeviceBase  = "https://login.microsoftonline.com/%s/oauth2/v2.0/devicecode"
)

type Config struct {
	DataDir          string
	ClientID         string
	Tenant           string
	TokenURL         string
	DeviceURL        string
	AuthzURL         string
	GraphBase        string
	TimeZone         string
	HTTPClient       *http.Client
	Now              func() time.Time
	Sleep            func(time.Duration)
	UserAgent        string
	AcceptLanguage   string
	MaxResponseBytes int64
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func defaultDataDir() string {
	if value := os.Getenv("TEAMS_DATA_DIR"); value != "" {
		return value
	}
	if info, err := os.Stat("/data"); err == nil && info.IsDir() {
		return "/data"
	}
	if state := os.Getenv("XDG_STATE_HOME"); state != "" {
		return filepath.Join(state, "teams-stuff")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".local", "state", "teams-stuff")
	}
	return "/data"
}

func DefaultConfig() Config {
	return Config{
		DataDir:        defaultDataDir(),
		ClientID:       envOr("TEAMS_CLIENT_ID", DefaultClientID),
		Tenant:         envOr("TEAMS_TENANT", DefaultTenant),
		GraphBase:      defaultGraphBase,
		TimeZone:       envOr("TEAMS_TIMEZONE", localTimeZone()),
		UserAgent:      DefaultUserAgent,
		AcceptLanguage: DefaultAcceptLang,
	}
}

func localTimeZone() string {
	if tz := strings.TrimPrefix(os.Getenv("TZ"), ":"); tz != "" {
		if _, err := time.LoadLocation(tz); err == nil {
			return tz
		}
	}
	if target, err := os.Readlink("/etc/localtime"); err == nil {
		if index := strings.Index(target, "zoneinfo/"); index >= 0 {
			name := target[index+len("zoneinfo/"):]
			if _, err := time.LoadLocation(name); err == nil {
				return name
			}
		}
	}
	name := time.Local.String()
	if name == "" || name == "Local" {
		return "UTC"
	}
	return name
}

func (c Config) withDefaults() Config {
	d := DefaultConfig()
	if c.DataDir == "" {
		c.DataDir = d.DataDir
	}
	if c.ClientID == "" {
		c.ClientID = d.ClientID
	}
	if c.Tenant == "" {
		c.Tenant = d.Tenant
	}
	if c.TokenURL == "" {
		c.TokenURL = fmt.Sprintf(defaultTokenBase, c.Tenant)
	}
	if c.DeviceURL == "" {
		c.DeviceURL = fmt.Sprintf(defaultDeviceBase, c.Tenant)
	}
	if c.AuthzURL == "" {
		c.AuthzURL = defaultAuthzURL
	}
	if c.GraphBase == "" {
		c.GraphBase = d.GraphBase
	}
	if c.TimeZone == "" {
		c.TimeZone = d.TimeZone
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.Sleep == nil {
		c.Sleep = time.Sleep
	}
	if c.UserAgent == "" {
		c.UserAgent = d.UserAgent
	}
	if c.AcceptLanguage == "" {
		c.AcceptLanguage = d.AcceptLanguage
	}
	if c.MaxResponseBytes <= 0 {
		c.MaxResponseBytes = DefaultMaxResponse
	}
	return c
}

type AuthError struct {
	Reason    string
	Permanent bool
}

func (e *AuthError) Error() string {
	return e.Reason
}

type DeviceCode struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	Message         string `json:"message"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Scope        string `json:"scope"`
}

func jwtClaims(token string) map[string]any {
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return map[string]any{}
	}
	data, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return map[string]any{}
	}
	var claims map[string]any
	if json.Unmarshal(data, &claims) != nil {
		return map[string]any{}
	}
	return claims
}

func (s *Session) loginScope() string {
	return scopeFor(AudienceSpaces)
}

func (s *Session) startDeviceCode(ctx context.Context) (*DeviceCode, error) {
	form := url.Values{}
	form.Set("client_id", s.cfg.ClientID)
	form.Set("scope", s.loginScope())
	headers := map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
	status, _, body, err := s.request(ctx, http.MethodPost, s.cfg.DeviceURL, headers, []byte(form.Encode()))
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, newAPIError(status, body)
	}
	var device DeviceCode
	if err := json.Unmarshal(body, &device); err != nil || device.DeviceCode == "" {
		return nil, &APIError{Status: status, Body: "unreadable device code response"}
	}
	return &device, nil
}

func (s *Session) pollDeviceCode(ctx context.Context, deviceCode string) (*tokenResponse, error) {
	form := url.Values{}
	form.Set("client_id", s.cfg.ClientID)
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:device_code")
	form.Set("device_code", deviceCode)
	headers := map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
	status, _, body, err := s.request(ctx, http.MethodPost, s.cfg.TokenURL, headers, []byte(form.Encode()))
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		apiErr := newAPIError(status, body)
		code, _ := apiErr.Payload["error"].(string)
		if code == "authorization_pending" {
			return nil, errPending
		}
		if code == "slow_down" {
			return nil, errSlowDown
		}
		return nil, apiErr
	}
	var response tokenResponse
	if err := json.Unmarshal(body, &response); err != nil || response.AccessToken == "" {
		return nil, &APIError{Status: status, Body: "unreadable token response"}
	}
	return &response, nil
}

var (
	errPending  = errors.New("authorization pending")
	errSlowDown = errors.New("slow down")
)

func (s *Session) Login(ctx context.Context, output io.Writer) error {
	device, err := s.startDeviceCode(ctx)
	if err != nil {
		return err
	}
	message := device.Message
	if message == "" {
		message = fmt.Sprintf("Open %s and enter %s", device.VerificationURI, device.UserCode)
	}
	fmt.Fprintln(output, message)
	interval := device.Interval
	if interval < 1 {
		interval = 1
	}
	expires := device.ExpiresIn
	if expires <= 0 {
		expires = 900
	}
	deadline := time.Now().Add(time.Duration(expires) * time.Second)
	for time.Now().Before(deadline) {
		timer := time.NewTimer(time.Duration(interval) * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
		response, err := s.pollDeviceCode(ctx, device.DeviceCode)
		if errors.Is(err, errPending) {
			continue
		}
		if errors.Is(err, errSlowDown) {
			interval += 5
			continue
		}
		if err != nil {
			return err
		}
		if response.RefreshToken == "" {
			return &APIError{Status: 200, Body: "sign-in returned no refresh token"}
		}
		claims := jwtClaims(response.IDToken)
		user, _ := claims["preferred_username"].(string)
		if user == "" {
			user, _ = claims["name"].(string)
		}
		lock, err := s.lock()
		if err != nil {
			return err
		}
		doc := s.loadToken()
		doc.RefreshToken = response.RefreshToken
		doc.User = user
		doc.Obtained = s.cfg.Now().UTC().Format("2006-01-02T15:04:05Z")
		doc.ClientID = s.cfg.ClientID
		doc.AudienceTokens = nil
		saveErr := s.saveToken(doc)
		unlock(lock)
		if saveErr != nil {
			return saveErr
		}
		if user != "" {
			fmt.Fprintf(output, "Signed in as %s\n", user)
		} else {
			fmt.Fprintln(output, "Signed in as Teams account")
		}
		return nil
	}
	return &AuthError{Reason: "Teams sign-in expired before it was completed"}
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
	if code, ok := e.Payload["error"].(string); ok && code != "" {
		return fmt.Sprintf("HTTP %d: %s", e.Status, code)
	}
	if code, ok := e.Payload["error"].(map[string]any); ok {
		if inner, _ := code["code"].(string); inner != "" {
			return fmt.Sprintf("HTTP %d: %s", e.Status, inner)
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
	Scope       string  `json:"scope,omitempty"`
}

type CachedSkypeSession struct {
	SkypeToken string  `json:"skype_token"`
	ExpiresAt  float64 `json:"expires_at"`
	Region     string  `json:"region,omitempty"`
	ChatBase   string  `json:"chat_service,omitempty"`
}

type TokenDocument struct {
	RefreshToken   string                 `json:"refresh_token,omitempty"`
	AccessToken    string                 `json:"access_token,omitempty"`
	ExpiresAt      float64                `json:"expires_at,omitempty"`
	Scope          string                 `json:"scope,omitempty"`
	User           string                 `json:"user,omitempty"`
	Obtained       string                 `json:"obtained,omitempty"`
	ClientID       string                 `json:"client_id,omitempty"`
	AudienceTokens map[string]CachedToken `json:"audience_tokens,omitempty"`
	SkypeSession   *CachedSkypeSession    `json:"skype_session,omitempty"`
}

type Session struct {
	cfg Config
}

func NewSession(cfg Config) *Session {
	return &Session{cfg: cfg.withDefaults()}
}

func (s *Session) Config() Config {
	return s.cfg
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
	syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
	file.Close()
}

func (s *Session) loadToken() TokenDocument {
	var doc TokenDocument
	data, err := os.ReadFile(s.tokenPath())
	if err == nil {
		json.Unmarshal(data, &doc)
	}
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
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(temporary, target)
}

func (s *Session) client() *http.Client {
	if s.cfg.HTTPClient != nil {
		return s.cfg.HTTPClient
	}
	return &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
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
	if err != nil {
		return response.StatusCode, response.Header, data, err
	}
	return response.StatusCode, response.Header, data, nil
}

func scopeFor(resource string) string {
	return resource + "/.default openid profile offline_access"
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
	headers := map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
	status, _, body, err := s.request(ctx, http.MethodPost, s.cfg.TokenURL, headers, []byte(form.Encode()))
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
			return "", &AuthError{
				Reason:    fmt.Sprintf("Teams sign-in expired or was revoked (%s): run 'teams login'", description),
				Permanent: true,
			}
		}
		return "", apiErr
	}
	var response struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
		Scope        string `json:"scope"`
	}
	if err := json.Unmarshal(body, &response); err != nil || response.AccessToken == "" {
		return "", &APIError{Status: status, Body: "unreadable token response"}
	}
	expiresIn := response.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 3600
	}
	if response.RefreshToken != "" {
		doc.RefreshToken = response.RefreshToken
	}
	if doc.AudienceTokens == nil {
		doc.AudienceTokens = map[string]CachedToken{}
	}
	doc.AudienceTokens[resource] = CachedToken{
		AccessToken: response.AccessToken,
		ExpiresAt:   float64(now.Unix() + expiresIn),
		Scope:       response.Scope,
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
	GTMs       map[string]string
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

func (s *Session) storeSkypeSession(session *skypeSession, expiresAt float64) error {
	lock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock(lock)
	doc := s.loadToken()
	doc.SkypeSession = &CachedSkypeSession{
		SkypeToken: session.SkypeToken,
		ExpiresAt:  expiresAt,
		Region:     session.Region,
		ChatBase:   session.ChatBase,
	}
	return s.saveToken(doc)
}

func (s *Session) skypeSession(ctx context.Context) (*skypeSession, error) {
	if cached := s.cachedSkypeSession(); cached != nil {
		return cached, nil
	}
	spacesToken, err := s.accessToken(ctx, AudienceSpaces)
	if err != nil {
		return nil, err
	}
	headers := map[string]string{
		"Authorization": "Bearer " + spacesToken,
		"Content-Type":  "application/json",
	}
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
	gtms := map[string]string{}
	for key, raw := range response.RegionGTMs {
		var value string
		if json.Unmarshal(raw, &value) == nil && value != "" {
			gtms[key] = value
		}
	}
	chatBase := gtms["chatService"]
	if chatBase == "" {
		return nil, &APIError{Status: status, Body: "authz did not include chatService"}
	}
	session := &skypeSession{
		SkypeToken: response.Tokens.SkypeToken,
		Region:     response.Region,
		ChatBase:   strings.TrimRight(chatBase, "/"),
		GTMs:       gtms,
	}
	expiresIn := response.Tokens.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 2700
	}
	if err := s.storeSkypeSession(session, float64(s.cfg.Now().Unix()+expiresIn)); err != nil {
		return nil, err
	}
	return session, nil
}

func (s *Session) graphGet(ctx context.Context, target string) ([]byte, string, error) {
	token, err := s.accessToken(ctx, AudienceGraph)
	if err != nil {
		return nil, "", err
	}
	headers := map[string]string{
		"Authorization": "Bearer " + token,
		"Prefer":        fmt.Sprintf(`outlook.timezone="%s"`, s.cfg.TimeZone),
	}
	return s.getWithRetry(ctx, target, headers)
}

func (s *Session) getWithRetry(ctx context.Context, target string, headers map[string]string) ([]byte, string, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		status, respHeaders, body, err := s.request(ctx, http.MethodGet, target, headers, nil)
		if err != nil {
			lastErr = err
		} else if status >= 200 && status < 300 {
			return body, respHeaders.Get("Retry-After"), nil
		} else if status == http.StatusTooManyRequests || status >= 500 {
			lastErr = newAPIError(status, body)
			if attempt < 2 {
				delay := retryDelay(respHeaders.Get("Retry-After"), attempt)
				s.cfg.Sleep(delay)
				continue
			}
		} else {
			return nil, "", newAPIError(status, body)
		}
		if attempt < 2 && isRetryable(lastErr) {
			s.cfg.Sleep(retryDelay("", attempt))
			continue
		}
		break
	}
	return nil, "", lastErr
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
			if seconds > 30 {
				seconds = 30
			}
			return time.Duration(seconds) * time.Second
		}
		if parsed, err := http.ParseTime(header); err == nil {
			delay := time.Until(parsed)
			if delay > 0 && delay <= 30*time.Second {
				return delay
			}
		}
	}
	return time.Duration(500*(attempt+1)) * time.Millisecond
}
