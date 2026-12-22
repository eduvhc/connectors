package teams

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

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

var (
	errPending  = errors.New("authorization pending")
	errSlowDown = errors.New("slow down")
)

func jwtClaims(token string) map[string]any {
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return nil
	}
	data, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil
	}
	var claims map[string]any
	if json.Unmarshal(data, &claims) != nil {
		return nil
	}
	return claims
}

func (s *Session) postForm(ctx context.Context, target string, form url.Values) (int, []byte, error) {
	headers := map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
	status, _, body, err := s.request(ctx, http.MethodPost, target, headers, []byte(form.Encode()))
	if err != nil {
		return 0, nil, err
	}
	return status, body, nil
}

func (s *Session) startDeviceCode(ctx context.Context) (*DeviceCode, error) {
	form := url.Values{}
	form.Set("client_id", s.cfg.ClientID)
	form.Set("scope", scopeFor(AudienceSpaces))
	status, body, err := s.postForm(ctx, s.cfg.DeviceURL, form)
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
	status, body, err := s.postForm(ctx, s.cfg.TokenURL, form)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		apiErr := newAPIError(status, body)
		code, _ := apiErr.Payload["error"].(string)
		switch code {
		case "authorization_pending":
			return nil, errPending
		case "slow_down":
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

func sleepContext(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (s *Session) saveLogin(refreshToken, user string) error {
	return s.updateToken(func(doc *TokenDocument) error {
		doc.RefreshToken = refreshToken
		doc.User = user
		doc.Obtained = s.cfg.Now().UTC().Format(time.RFC3339)
		doc.ClientID = s.cfg.ClientID
		doc.AudienceTokens = nil
		doc.SkypeSession = nil
		return nil
	})
}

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
	interval := max(device.Interval, 1)
	expires := device.ExpiresIn
	if expires <= 0 {
		expires = 900
	}
	deadline := time.Now().Add(time.Duration(expires) * time.Second)
	for time.Now().Before(deadline) {
		if err := sleepContext(ctx, time.Duration(interval)*time.Second); err != nil {
			return err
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
		if err := s.saveLogin(response.RefreshToken, user); err != nil {
			return err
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
