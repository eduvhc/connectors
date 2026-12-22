package teams

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func scopeFor(resource string) string {
	return resource + scopeSuffix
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
	doc := s.loadTokenLocked()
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
	form.Set(formClientID, clientID)
	form.Set(formGrantType, grantRefresh)
	form.Set(formRefreshToken, doc.RefreshToken)
	form.Set(formScope, scopeFor(resource))
	status, body, err := s.postForm(ctx, s.cfg.TokenURL, form)
	if err != nil {
		return "", err
	}
	if !isSuccess(status) {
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
		ExpiresAt:   tokenExpiry(now, response.ExpiresIn, defaultTokenLifetime),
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

func (s *Session) skypeSession(ctx context.Context) (*skypeSession, error) {
	if cached := s.cachedSkypeSession(); cached != nil {
		return cached, nil
	}
	spacesToken, err := s.accessToken(ctx, AudienceSpaces)
	if err != nil {
		return nil, err
	}
	status, _, body, err := s.request(ctx, http.MethodPost, s.cfg.AuthzURL, s.cfg.Identity.bearerHeaders(spacesToken), []byte("{}"))
	if err != nil {
		return nil, err
	}
	if !isSuccess(status) {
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
			ExpiresAt:  tokenExpiry(now, response.Tokens.ExpiresIn, defaultSkypeLifetime),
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

func (s *Session) graphGet(ctx context.Context, target string) ([]byte, error) {
	token, err := s.accessToken(ctx, AudienceGraph)
	if err != nil {
		return nil, err
	}
	return s.getWithRetry(ctx, target, s.cfg.Identity.graphHeaders(token, s.cfg.TimeZone))
}
