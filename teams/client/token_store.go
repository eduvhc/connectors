package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/eduvhc/connectors/kit/cliapp"
)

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

func (s *Session) ensureDataDir() error {
	return cliapp.EnsurePrivateDir(s.cfg.DataDir)
}

func (s *Session) tokenPath() string {
	return filepath.Join(s.cfg.DataDir, tokenFileName)
}

func (s *Session) readTokenFile() (TokenDocument, error) {
	var doc TokenDocument
	data, err := os.ReadFile(s.tokenPath())
	if errors.Is(err, os.ErrNotExist) {
		return doc, nil
	}
	if err != nil {
		return doc, err
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return TokenDocument{}, &AuthError{Reason: fmt.Sprintf("%s is corrupt (%v): fix or remove it, then run 'tms login'", s.tokenPath(), err)}
	}
	return doc, nil
}

func (s *Session) loadToken(ctx context.Context) (TokenDocument, error) {
	lock, err := s.lock(ctx)
	if err != nil {
		return TokenDocument{}, err
	}
	defer unlock(lock)
	return s.loadTokenLocked()
}

func (s *Session) loadTokenLocked() (TokenDocument, error) {
	if doc, ok := s.flushPending(); ok {
		return doc, nil
	}
	doc, err := s.readTokenFile()
	if err != nil || doc.RefreshToken != "" {
		return doc, err
	}
	seed, ok := s.credentialsToken()
	if !ok {
		return doc, nil
	}
	if seed.ClientID == "" {
		seed.ClientID = s.cfg.ClientID
	}
	if err := s.saveToken(seed); err != nil {
		fmt.Fprintf(s.cfg.Diagnostics, "tms: warning: could not save the sign-in seeded from TMS_CREDENTIALS: %v\n", err)
	}
	return seed, nil
}

func (s *Session) credentialsToken() (TokenDocument, bool) {
	raw := strings.TrimSpace(s.cfg.Credentials)
	if raw == "" {
		return TokenDocument{}, false
	}
	isPath := !strings.HasPrefix(raw, "{") && (strings.ContainsAny(raw, `/\`) || strings.HasPrefix(raw, "."))
	if !isPath {
		if info, err := os.Stat(raw); err == nil && !info.IsDir() {
			isPath = true
		}
	}
	if isPath {
		data, err := os.ReadFile(raw)
		if err != nil {
			return TokenDocument{}, false
		}
		raw = strings.TrimSpace(string(data))
	}
	if raw == "" {
		return TokenDocument{}, false
	}
	var doc TokenDocument
	if strings.HasPrefix(raw, "{") {
		if json.Unmarshal([]byte(raw), &doc) != nil {
			return TokenDocument{}, false
		}
	} else {
		doc.RefreshToken = raw
	}
	if doc.RefreshToken == "" {
		return TokenDocument{}, false
	}
	doc.AudienceTokens = nil
	doc.SkypeSession = nil
	return doc, true
}

func (s *Session) saveToken(doc TokenDocument) error {
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')
	return s.writeFile(s.tokenPath(), encoded)
}

func (s *Session) updateToken(ctx context.Context, update func(*TokenDocument) error) error {
	lock, err := s.lock(ctx)
	if err != nil {
		return err
	}
	defer unlock(lock)
	doc, err := s.loadTokenLocked()
	if err != nil {
		return err
	}
	if err := update(&doc); err != nil {
		return err
	}
	return s.saveToken(doc)
}

func (s *Session) replaceToken(ctx context.Context, doc TokenDocument) error {
	lock, err := s.lock(ctx)
	if err != nil {
		return err
	}
	defer unlock(lock)
	s.clearPending()
	return s.saveToken(doc)
}
