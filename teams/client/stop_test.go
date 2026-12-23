package client

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"
)

func TestQueryMessagesStopsAtTheKnownMessage(t *testing.T) {
	m := newTestMicrosoft(t)
	var older atomic.Int32
	m.setHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("syncState") == "older" {
			older.Add(1)
			writeTestJSON(w, map[string]any{"messages": []map[string]any{{"id": "m1", "content": "x", "from": "8:orgid:a"}}})
			return
		}
		writeTestJSON(w, map[string]any{
			"messages": []map[string]any{
				{"id": "m4", "content": "d", "from": "8:orgid:a"},
				{"id": "m3", "content": "c", "from": "8:orgid:a"},
				{"id": "m2", "content": "b", "from": "8:orgid:a"},
			},
			"_metadata": map[string]any{"backwardLink": m.base + "/chat/v1/users/ME/conversations/19%3Aa%40unq.gbl.spaces/messages?syncState=older"},
		})
	}))
	result, err := graphClient(t, m).QueryMessages(context.Background(), "19:a@unq.gbl.spaces", MessageQuery{Limit: 50, StopAtID: "m2"})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Messages) != 2 || result.Messages[0].ID != "m3" || result.Messages[1].ID != "m4" {
		t.Fatalf("messages = %+v", result.Messages)
	}
	if older.Load() != 0 {
		t.Fatal("paged past the known message")
	}
}
