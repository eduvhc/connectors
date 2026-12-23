package client

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func sessionWithSeed(t *testing.T, m *testMicrosoft, refresh string) (*Session, *bytes.Buffer) {
	t.Helper()
	cfg := testConfig(m)
	cfg.DataDir = t.TempDir()
	var log bytes.Buffer
	cfg.Diagnostics = &log
	seedToken(t, cfg, TokenDocument{RefreshToken: refresh, ClientID: DefaultClientID})
	return NewSession(cfg), &log
}

func TestRotatedRefreshTokenSaveIsRetried(t *testing.T) {
	m := newTestMicrosoft(t)
	session, log := sessionWithSeed(t, m, "refresh-0")
	var failures atomic.Int32
	real := session.writeFile
	session.writeFile = func(path string, data []byte) error {
		if failures.Add(1) == 1 {
			return errors.New("disk busy")
		}
		return real(path, data)
	}
	if _, err := session.accessToken(context.Background(), AudienceGraph); err != nil {
		t.Fatal(err)
	}
	if got := tokenOf(session).RefreshToken; got != "refresh-1" {
		t.Fatalf("rotated token not saved: %q", got)
	}
	if log.Len() != 0 {
		t.Fatalf("unexpected warning: %s", log.String())
	}
}

func TestRotatedRefreshTokenSurvivesFailedSave(t *testing.T) {
	m := newTestMicrosoft(t)
	session, log := sessionWithSeed(t, m, "refresh-0")
	session.writeFile = func(string, []byte) error { return errors.New("read-only disk") }
	token, err := session.accessToken(context.Background(), AudienceGraph)
	if err != nil || token != "graph-token" {
		t.Fatalf("token = %q, err = %v", token, err)
	}
	if !strings.Contains(log.String(), "could not save the rotated refresh token") || strings.Contains(log.String(), "refresh-1") {
		t.Fatalf("warning = %q", log.String())
	}
	if _, err := session.accessToken(context.Background(), AudienceSpaces); err != nil {
		t.Fatal(err)
	}
	m.methods.Lock()
	defer m.methods.Unlock()
	if len(m.refreshes) != 2 || m.refreshes[1] != "refresh-1" {
		t.Fatalf("second refresh used %v, want the rotated token", m.refreshes)
	}
}

func TestCorruptTokenFileIsReportedNotReseeded(t *testing.T) {
	m := newTestMicrosoft(t)
	cfg := testConfig(m)
	cfg.DataDir = t.TempDir()
	cfg.Credentials = "seed-rt"
	path := filepath.Join(cfg.DataDir, tokenFileName)
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := NewSession(cfg).accessToken(context.Background(), AudienceGraph)
	if err == nil || !strings.Contains(err.Error(), "corrupt") {
		t.Fatalf("err = %v", err)
	}
	if data, _ := os.ReadFile(path); string(data) != "{not json" {
		t.Fatalf("corrupt file was replaced: %q", data)
	}
}

func TestLoginReplacesCorruptTokenFile(t *testing.T) {
	m := newTestMicrosoft(t)
	cfg := testConfig(m)
	cfg.DataDir = t.TempDir()
	if err := os.WriteFile(filepath.Join(cfg.DataDir, tokenFileName), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	session := NewSession(cfg)
	if err := session.saveLogin(context.Background(), "new-rt", "me"); err != nil {
		t.Fatal(err)
	}
	if got := tokenOf(session).RefreshToken; got != "new-rt" {
		t.Fatalf("refresh token = %q", got)
	}
}

func TestLockWaitHonoursContext(t *testing.T) {
	m := newTestMicrosoft(t)
	holder, _ := sessionWithSeed(t, m, "refresh-0")
	file, err := holder.lock(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer unlock(file)
	waiter := NewSession(holder.cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	started := time.Now()
	if _, err := waiter.accessToken(ctx, AudienceGraph); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
	if time.Since(started) > 5*time.Second {
		t.Fatal("lock wait ignored the context")
	}
}

func TestLockWaitTimesOut(t *testing.T) {
	m := newTestMicrosoft(t)
	holder, _ := sessionWithSeed(t, m, "refresh-0")
	file, err := holder.lock(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer unlock(file)
	waiter := NewSession(holder.cfg)
	waiter.lockWait = 100 * time.Millisecond
	if _, err := waiter.accessToken(context.Background(), AudienceGraph); err == nil || !strings.Contains(err.Error(), "token.lock") {
		t.Fatalf("err = %v", err)
	}
}

func TestAuthStatusErrorsOmitURLQuery(t *testing.T) {
	m := newTestMicrosoft(t)
	cfg := testConfig(m)
	cfg.DataDir = t.TempDir()
	cfg.TokenURL = "http://127.0.0.1:1/token?secret=abc123"
	seedToken(t, cfg, TokenDocument{RefreshToken: "refresh-0", ClientID: DefaultClientID})
	status := NewClient(cfg).AuthStatus(context.Background())
	if len(status.Audiences) == 0 || status.Audiences[0].Error == "" {
		t.Fatalf("status = %+v", status)
	}
	for _, check := range status.Audiences {
		if strings.Contains(check.Error, "secret") || strings.Contains(check.Error, "/token") {
			t.Fatalf("error leaks the URL: %q", check.Error)
		}
	}
}
