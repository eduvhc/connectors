package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func peopleTestClient(t *testing.T) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer graph-token" {
			http.Error(w, "bad authorization", http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/users/rui.gaspar@example.com" || r.URL.Path == "/users/u1" {
			writeTestJSON(w, map[string]any{"id": "u1", "displayName": "Rui Gaspar", "mail": "rui.gaspar@example.com"})
			return
		}
		if r.URL.Path != "/users" {
			http.NotFound(w, r)
			return
		}
		filter := r.URL.Query().Get("$filter")
		switch {
		case strings.Contains(filter, "Rui"):
			writeTestJSON(w, map[string]any{"value": []map[string]any{
				{"id": "u2", "displayName": "Rui Silva", "mail": "rui.silva@example.com"},
				{"id": "u1", "displayName": "Rui Gaspar", "mail": "rui.gaspar@example.com"},
			}})
		case strings.Contains(filter, "Sam"):
			writeTestJSON(w, map[string]any{"value": []map[string]any{
				{"id": "s1", "displayName": "Sam", "userPrincipalName": "sam.one@example.com"},
				{"id": "s2", "displayName": "Sam", "userPrincipalName": "sam.two@example.com"},
			}})
		case strings.Contains(filter, "Eduardo"):
			writeTestJSON(w, map[string]any{"value": []map[string]any{
				{"id": "e1", "displayName": "Eduardo Carvalho", "mail": "eduardo@example.com"},
			}})
		default:
			writeTestJSON(w, map[string]any{"value": []any{}})
		}
	}))
	t.Cleanup(server.Close)
	cfg := Config{
		DataDir:          t.TempDir(),
		GraphBase:        server.URL,
		TimeZone:         "UTC",
		Now:              func() time.Time { return time.Unix(1000, 0) },
		MaxResponseBytes: DefaultMaxResponse,
	}
	seedToken(t, cfg, TokenDocument{
		RefreshToken: "refresh",
		ClientID:     DefaultClientID,
		AudienceTokens: map[string]CachedToken{
			AudienceGraph: {AccessToken: "graph-token", ExpiresAt: 2000},
		},
	})
	return NewClient(cfg)
}

func TestSearchAndResolvePeople(t *testing.T) {
	client := peopleTestClient(t)
	ctxx := context.Background()
	people, err := client.SearchPeople(ctxx, "Rui")
	if err != nil {
		t.Fatal(err)
	}
	if len(people) != 2 || people[0].Name != "Rui Gaspar" || people[1].Name != "Rui Silva" {
		t.Fatalf("unexpected people: %+v", people)
	}
	if people[0].MRI != "8:orgid:u1" || people[0].Email != "rui.gaspar@example.com" {
		t.Fatalf("unexpected person mapping: %+v", people[0])
	}
	person, err := client.ResolvePerson(ctxx, "Eduardo")
	if err != nil || person.MRI != "8:orgid:e1" {
		t.Fatalf("unique resolve failed: %+v %v", person, err)
	}
	person, err = client.ResolvePerson(ctxx, "rui.gaspar@example.com")
	if err != nil || person.MRI != "8:orgid:u1" {
		t.Fatalf("email resolve failed: %+v %v", person, err)
	}
	person, err = client.ResolvePerson(ctxx, "8:orgid:u1")
	if err != nil || person.Name != "Rui Gaspar" {
		t.Fatalf("MRI resolve failed: %+v %v", person, err)
	}
	person, err = client.ResolvePerson(ctxx, "8:some:opaque")
	if err != nil || person.MRI != "8:some:opaque" {
		t.Fatalf("direct MRI failed: %+v %v", person, err)
	}
	_, err = client.ResolvePerson(ctxx, "Rui")
	var ambiguous *AmbiguousPersonError
	if !errors.As(err, &ambiguous) || len(ambiguous.Candidates) != 2 {
		t.Fatalf("expected ambiguity, got %v", err)
	}
	_, err = client.ResolvePerson(ctxx, "Sam")
	if !errors.As(err, &ambiguous) || len(ambiguous.Candidates) != 2 || ambiguous.Candidates[0].Email == ambiguous.Candidates[1].Email {
		t.Fatalf("expected duplicate name candidates with distinct emails: %+v %v", ambiguous, err)
	}
	_, err = client.ResolvePerson(ctxx, "Nobody")
	if !errors.Is(err, ErrPersonNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
	encoded, _ := json.Marshal(people)
	if !strings.Contains(string(encoded), "8:orgid:u1") {
		t.Fatalf("unexpected person json: %s", encoded)
	}
}
