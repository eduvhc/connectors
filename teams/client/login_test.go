package client

import (
	"bytes"
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestLoginDeviceCodePollsAndSavesToken(t *testing.T) {
	polls := atomic.Int32{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		switch r.URL.Path {
		case "/device":
			if r.Form.Get("client_id") == "" || !strings.Contains(r.Form.Get("scope"), "api.spaces.skype.com") {
				http.Error(w, "bad device form", http.StatusBadRequest)
				return
			}
			writeTestJSON(w, map[string]any{
				"device_code": "device", "user_code": "CODE", "verification_uri": "https://login.example/device",
				"message": "Open https://login.example/device and enter CODE", "expires_in": 30, "interval": 1,
			})
		case "/token":
			if r.Form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:device_code" {
				http.Error(w, "bad grant", http.StatusBadRequest)
				return
			}
			if polls.Add(1) == 1 {
				w.WriteHeader(http.StatusBadRequest)
				writeTestJSON(w, map[string]any{"error": "authorization_pending"})
				return
			}
			header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`))
			payload := base64.RawURLEncoding.EncodeToString([]byte(`{"preferred_username":"me@example.com"}`))
			writeTestJSON(w, map[string]any{
				"access_token": "token", "refresh_token": "refresh-login", "id_token": header + "." + payload + ".sig", "expires_in": 3600,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	cfg := Config{
		DataDir:   t.TempDir(),
		ClientID:  DefaultClientID,
		TokenURL:  server.URL + "/token",
		DeviceURL: server.URL + "/device",
		AuthzURL:  server.URL,
		GraphBase: server.URL,
		TimeZone:  "UTC",
		Now:       func() time.Time { return time.Unix(1000, 0) },
	}
	client := NewClient(cfg)
	var output bytes.Buffer
	if err := client.Session().Login(context.Background(), &output); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "Open https://login.example/device and enter CODE") || !strings.Contains(output.String(), "Signed in as me@example.com") {
		t.Fatalf("unexpected login output: %q", output.String())
	}
	doc := client.Session().loadToken()
	if doc.RefreshToken != "refresh-login" || doc.User != "me@example.com" || doc.ClientID != DefaultClientID || doc.Obtained == "" {
		t.Fatalf("unexpected saved login: %+v", doc)
	}
	if polls.Load() != 2 {
		t.Fatalf("expected two polls, got %d", polls.Load())
	}
	info, err := os.Stat(filepath.Join(cfg.DataDir, "token.json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("token file permissions: %v %v", info, err)
	}
}
