package teams

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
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
	if err := os.MkdirAll(s.cfg.DataDir, privateDirMode); err != nil {
		return err
	}
	return os.Chmod(s.cfg.DataDir, privateDirMode)
}

func (s *Session) tokenPath() string {
	return filepath.Join(s.cfg.DataDir, tokenFileName)
}

func (s *Session) lock() (*os.File, error) {
	if err := s.ensureDataDir(); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(filepath.Join(s.cfg.DataDir, tokenLockFileName), os.O_CREATE|os.O_RDWR, privateFileMode)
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

func (s *Session) readTokenFile() TokenDocument {
	var doc TokenDocument
	data, err := os.ReadFile(s.tokenPath())
	if err == nil {
		if json.Unmarshal(data, &doc) != nil {
			doc = TokenDocument{}
		}
	}
	return doc
}

func (s *Session) loadToken() TokenDocument {
	lock, err := s.lock()
	if err != nil {
		return s.readTokenFile()
	}
	defer unlock(lock)
	return s.loadTokenLocked()
}

func (s *Session) loadTokenLocked() TokenDocument {
	doc := s.readTokenFile()
	if doc.RefreshToken != "" {
		return doc
	}
	seed, ok := s.credentialsToken()
	if !ok {
		return doc
	}
	if seed.ClientID == "" {
		seed.ClientID = s.cfg.ClientID
	}
	if err := s.saveToken(seed); err != nil {
		return seed
	}
	return seed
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
	if err := s.ensureDataDir(); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')
	target := s.tokenPath()
	temporary := target + tokenTempSuffix
	file, err := os.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, privateFileMode)
	if err != nil {
		return err
	}
	if _, err := file.Write(encoded); err != nil {
		file.Close()
		return err
	}
	if err := file.Chmod(privateFileMode); err != nil {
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
	doc := s.loadTokenLocked()
	if err := update(&doc); err != nil {
		return err
	}
	return s.saveToken(doc)
}
