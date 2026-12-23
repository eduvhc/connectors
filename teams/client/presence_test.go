package client

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type presenceCall struct {
	Method string
	Path   string
	Body   map[string]any
	Length int
}

type presenceRecorder struct {
	mu    sync.Mutex
	calls []presenceCall
}

func (r *presenceRecorder) record(call presenceCall) {
	r.mu.Lock()
	r.calls = append(r.calls, call)
	r.mu.Unlock()
}

func (r *presenceRecorder) list() []presenceCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]presenceCall(nil), r.calls...)
}

func presenceTestServer(t *testing.T) (*httptest.Server, Config, *presenceRecorder) {
	t.Helper()
	recorder := &presenceRecorder{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/token":
			r.ParseForm()
			if !strings.Contains(r.Form.Get("scope"), AudiencePresence) {
				http.Error(w, "bad scope", http.StatusBadRequest)
				return
			}
			writeTestJSON(w, map[string]any{"access_token": "presence-token", "refresh_token": "refresh-1", "expires_in": 3600})
		case r.URL.Path == "/presence/v1/me/presence":
			if r.Header.Get("Authorization") != "Bearer presence-token" {
				http.Error(w, "bad authorization", http.StatusUnauthorized)
				return
			}
			writeTestJSON(w, map[string]any{
				"availability":       "Available",
				"activity":           "Available",
				"deviceType":         "Web",
				"calendarData":       map[string]any{"isOutOfOffice": false},
				"forcedAvailability": map[string]any{"availability": "Away", "activity": "Away"},
			})
		case strings.HasPrefix(r.URL.Path, "/presence/v1/me/"):
			if r.Header.Get("Authorization") != "Bearer presence-token" {
				http.Error(w, "bad authorization", http.StatusUnauthorized)
				return
			}
			data, _ := io.ReadAll(r.Body)
			call := presenceCall{Method: r.Method, Path: r.URL.Path, Length: len(data)}
			if len(data) > 0 {
				_ = json.Unmarshal(data, &call.Body)
			}
			recorder.record(call)
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	}))
	cfg := Config{
		DataDir:      t.TempDir(),
		TokenURL:     server.URL + "/token",
		AuthzURL:     server.URL + "/authz",
		GraphBase:    server.URL + "/graph",
		PresenceBase: server.URL + "/presence/v1/me",
		TimeZone:     "UTC",
	}
	return server, cfg, recorder
}

func TestPresenceStatus(t *testing.T) {
	server, cfg, _ := presenceTestServer(t)
	defer server.Close()
	seedToken(t, cfg, TokenDocument{RefreshToken: "refresh-0", ClientID: DefaultClientID})
	status, err := NewClient(cfg).Presence(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if status.Availability != PresenceAvailable || status.Forced == nil || status.Forced.Availability != PresenceAway || status.OutOfOffice {
		t.Fatalf("unexpected presence status: %+v", status)
	}
}

func TestPresenceSessionHeartbeat(t *testing.T) {
	server, cfg, recorder := presenceTestServer(t)
	defer server.Close()
	seedToken(t, cfg, TokenDocument{RefreshToken: "refresh-0", ClientID: DefaultClientID})
	session := NewClient(cfg).NewPresenceSession("endpoint-1")
	if err := session.Heartbeat(context.Background(), PresenceState{Availability: PresenceAway, Activity: ActivityAway}); err != nil {
		t.Fatal(err)
	}
	calls := recorder.list()
	if len(calls) != 2 {
		t.Fatalf("expected endpoint and activity calls, got %+v", calls)
	}
	if calls[0].Method != http.MethodPut || calls[0].Path != "/presence/v1/me/endpoints/" {
		t.Fatalf("unexpected endpoint call: %+v", calls[0])
	}
	if calls[0].Body["id"] != "endpoint-1" || calls[0].Body["availability"] != PresenceAway || calls[0].Body["activity"] != ActivityAway || calls[0].Body["deviceType"] != presenceDeviceWeb {
		t.Fatalf("unexpected endpoint body: %+v", calls[0].Body)
	}
	if calls[1].Method != http.MethodPost || calls[1].Path != "/presence/v1/me/reportmyactivity/" || calls[1].Body["endpointId"] != "endpoint-1" || calls[1].Body["isActive"] != true {
		t.Fatalf("unexpected activity call: %+v", calls[1])
	}
	if err := session.Heartbeat(context.Background(), PresenceState{}); !errors.Is(err, errPresenceAvailabilityRequired) {
		t.Fatalf("expected availability error, got %v", err)
	}
}

func TestPreferredPresenceSetAndClear(t *testing.T) {
	server, cfg, recorder := presenceTestServer(t)
	defer server.Close()
	seedToken(t, cfg, TokenDocument{RefreshToken: "refresh-0", ClientID: DefaultClientID})
	client := NewClient(cfg)
	if err := client.SetPreferredPresence(context.Background(), PresenceState{Availability: PresenceOffline}); err != nil {
		t.Fatal(err)
	}
	if err := client.ClearPreferredPresence(context.Background()); err != nil {
		t.Fatal(err)
	}
	calls := recorder.list()
	if len(calls) != 2 {
		t.Fatalf("expected set and clear calls, got %+v", calls)
	}
	if !strings.HasSuffix(calls[0].Path, presenceForceAvailabilityPath) || calls[0].Body["availability"] != PresenceOffline || calls[0].Body["activity"] != ActivityOffWork {
		t.Fatalf("unexpected preferred call: %+v", calls[0])
	}
	if calls[1].Method != http.MethodPut || !strings.HasSuffix(calls[1].Path, presenceForceAvailabilityPath) || calls[1].Length != 0 {
		t.Fatalf("clear should send an empty PUT body: %+v", calls[1])
	}
	if err := client.SetPreferredPresence(context.Background(), PresenceState{}); !errors.Is(err, errPresenceAvailabilityRequired) {
		t.Fatalf("expected availability error, got %v", err)
	}
}

func TestPresenceControllerStaticPolicy(t *testing.T) {
	server, cfg, recorder := presenceTestServer(t)
	defer server.Close()
	seedToken(t, cfg, TokenDocument{RefreshToken: "refresh-0", ClientID: DefaultClientID})
	client := NewClient(cfg)
	policy := StaticPresencePolicy{
		State:     PresenceState{Availability: PresenceAway, Activity: ActivityAway},
		Preferred: &PresenceState{Availability: PresenceAway, Activity: ActivityAway},
	}
	if err := client.NewPresenceController("endpoint-static", policy).Step(context.Background(), time.Unix(1000, 0)); err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, call := range recorder.list() {
		for _, suffix := range []string{presenceForceAvailabilityPath, presenceEndpointsPath, presenceReportActivityPath} {
			if strings.HasSuffix(call.Path, suffix) {
				paths = append(paths, suffix)
				break
			}
		}
	}
	expected := []string{presenceForceAvailabilityPath, presenceEndpointsPath, presenceReportActivityPath}
	if strings.Join(paths, ",") != strings.Join(expected, ",") {
		t.Fatalf("unexpected controller calls: %v", paths)
	}
}
