package client

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func foreignServer(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		writeTestJSON(w, map[string]any{"value": []any{}, "conversations": []any{}, "messages": []any{}})
	}))
	t.Cleanup(server.Close)
	return server, &hits
}

func TestGraphNextLinkToAnotherHostIsNotFollowed(t *testing.T) {
	m := newTestMicrosoft(t)
	foreign, hits := foreignServer(t)
	m.setHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeTestJSON(w, map[string]any{"value": []any{}, "@odata.nextLink": foreign.URL + "/steal"})
	}))
	_, err := graphClient(t, m).Teams(context.Background())
	if err == nil || !strings.Contains(err.Error(), "outside") {
		t.Fatalf("err = %v", err)
	}
	if hits.Load() != 0 {
		t.Fatal("bearer token reached another host")
	}
}

func TestChatBackwardLinkToAnotherHostIsNotFollowed(t *testing.T) {
	m := newTestMicrosoft(t)
	foreign, hits := foreignServer(t)
	m.setHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeTestJSON(w, map[string]any{"messages": []any{}, "conversations": []any{}, "_metadata": map[string]any{"backwardLink": foreign.URL + "/steal"}})
	}))
	c := graphClient(t, m)
	if _, err := c.Messages(context.Background(), "19:a@unq.gbl.spaces", MessageOptions{Limit: 5}); err == nil {
		t.Fatal("expected error for messages")
	}
	if _, err := c.Conversations(context.Background(), 5); err == nil {
		t.Fatal("expected error for conversations")
	}
	if hits.Load() != 0 {
		t.Fatal("skype token reached another host")
	}
}

func TestPaginationLoopsAreStopped(t *testing.T) {
	m := newTestMicrosoft(t)
	m.setHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeTestJSON(w, map[string]any{
			"value":           []any{},
			"messages":        []any{},
			"@odata.nextLink": m.base + r.URL.Path + "?" + r.URL.RawQuery,
			"_metadata":       map[string]any{"backwardLink": m.base + r.URL.Path + "?" + r.URL.RawQuery},
		})
	}))
	c := graphClient(t, m)
	if _, err := c.Teams(context.Background()); err == nil || !strings.Contains(err.Error(), "loop") {
		t.Fatalf("teams err = %v", err)
	}
	if _, err := c.QueryMessages(context.Background(), "19:a@unq.gbl.spaces", MessageQuery{Limit: 5}); err == nil || !strings.Contains(err.Error(), "loop") {
		t.Fatalf("messages err = %v", err)
	}
}

func TestPaginationStopsAtThePageLimit(t *testing.T) {
	m := newTestMicrosoft(t)
	var page atomic.Int32
	m.setHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeTestJSON(w, map[string]any{
			"value":           []any{},
			"@odata.nextLink": fmt.Sprintf("%s/graph/me/joinedTeams?page=%d", m.base, page.Add(1)),
		})
	}))
	_, err := graphClient(t, m).Teams(context.Background())
	if err == nil || !strings.Contains(err.Error(), "pages") {
		t.Fatalf("err = %v", err)
	}
	if page.Load() > maxPages+1 {
		t.Fatalf("fetched %d pages", page.Load())
	}
}

func TestRelativeLinksResolveAgainstTheBase(t *testing.T) {
	p, err := newPager("https://chat.example/base")
	if err != nil {
		t.Fatal(err)
	}
	next, err := p.next("/v1/users/ME/conversations?x=1")
	if err != nil || next != "https://chat.example/base/v1/users/ME/conversations?x=1" {
		t.Fatalf("next = %q, err = %v", next, err)
	}
	if _, err := p.next("http://chat.example/other"); err == nil {
		t.Fatal("scheme downgrade accepted")
	}
	if _, err := p.next("https://chat.example.evil.test/x"); err == nil {
		t.Fatal("other host accepted")
	}
}
