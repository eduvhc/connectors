package teams

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestPresenceStatusSessionAndPreferredOverride(t *testing.T) {
	var mu sync.Mutex
	var bodies []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/token":
			r.ParseForm()
			scope := r.Form.Get("scope")
			if !strings.Contains(scope, AudiencePresence) {
				http.Error(w, "bad scope", http.StatusBadRequest)
				return
			}
			writeTestJSON(w, map[string]any{"access_token": "presence-token", "refresh_token": "refresh-1", "expires_in": 3600})
		case strings.HasPrefix(r.URL.Path, "/presence/v1/me/"):
			if r.Header.Get("Authorization") != "Bearer presence-token" {
				http.Error(w, "bad authorization", http.StatusUnauthorized)
				return
			}
			switch r.URL.Path {
			case "/presence/v1/me/presence":
				writeTestJSON(w, map[string]any{
					"availability":       "Available",
					"activity":           "Available",
					"deviceType":         "Web",
					"calendarData":       map[string]any{"isOutOfOffice": false},
					"forcedAvailability": map[string]any{"availability": "Away", "activity": "Away"},
				})
			case "/presence/v1/me/endpoints/", "/presence/v1/me/reportmyactivity/", "/presence/v1/me/forceavailability/":
				data, _ := io.ReadAll(r.Body)
				if len(data) > 0 {
					var body map[string]any
					if json.Unmarshal(data, &body) == nil {
						mu.Lock()
						bodies = append(bodies, body)
						mu.Unlock()
					}
				}
				w.WriteHeader(http.StatusOK)
			default:
				http.NotFound(w, r)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	cfg := Config{
		DataDir:      t.TempDir(),
		TokenURL:     server.URL + "/token",
		AuthzURL:     server.URL + "/authz",
		GraphBase:    server.URL + "/graph",
		PresenceBase: server.URL + "/presence/v1/me",
		TimeZone:     "UTC",
	}
	seedToken(t, cfg, TokenDocument{RefreshToken: "refresh-0", ClientID: DefaultClientID})
	client := NewClient(cfg)
	status, err := client.Presence(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if status.Availability != PresenceAvailable || status.Forced == nil || status.Forced.Availability != PresenceAway || status.OutOfOffice {
		t.Fatalf("unexpected presence status: %+v", status)
	}
	session := client.NewPresenceSession("endpoint-1")
	if err := session.Heartbeat(context.Background(), PresenceState{Availability: PresenceAway, Activity: ActivityAway}); err != nil {
		t.Fatal(err)
	}
	if err := client.SetPreferredPresence(context.Background(), PresenceState{Availability: PresenceOffline}); err != nil {
		t.Fatal(err)
	}
	if err := client.ClearPreferredPresence(context.Background()); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(bodies) < 3 {
		t.Fatalf("missing presence requests: %+v", bodies)
	}
	endpoint := bodies[0]
	if endpoint["id"] != "endpoint-1" || endpoint["availability"] != PresenceAway || endpoint["activity"] != ActivityAway || endpoint["deviceType"] != "Web" {
		t.Fatalf("unexpected endpoint body: %+v", endpoint)
	}
	activity := bodies[1]
	if activity["endpointId"] != "endpoint-1" || activity["isActive"] != true {
		t.Fatalf("unexpected activity body: %+v", activity)
	}
	preferred := bodies[2]
	if preferred["availability"] != PresenceOffline || preferred["activity"] != ActivityOffWork {
		t.Fatalf("unexpected preferred body: %+v", preferred)
	}
	if err := client.SetPreferredPresence(context.Background(), PresenceState{}); err == nil {
		t.Fatal("empty availability should fail")
	}
}
