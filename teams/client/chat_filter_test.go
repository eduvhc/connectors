package client

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestQueryMessagesFiltersBySenderAndScans(t *testing.T) {
	m := newTestMicrosoft(t)
	m.setHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/conversations/") {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("syncState") == "older" {
			writeTestJSON(w, map[string]any{
				"messages": []map[string]any{
					{"id": "m2", "content": "older match", "from": "8:orgid:a", "imdisplayname": "Ana", "originalarrivaltime": 1766400100000.0},
					{"id": "m1", "content": "older other", "from": "8:orgid:b", "imdisplayname": "Bo", "originalarrivaltime": 1766400000000.0},
				},
				"_metadata": map[string]any{},
			})
			return
		}
		writeTestJSON(w, map[string]any{
			"messages": []map[string]any{
				{"id": "m4", "content": "new other", "from": "https://emea.ng.msg.teams.microsoft.com/v1/users/ME/contacts/8:orgid:b", "imdisplayname": "Bo", "originalarrivaltime": 1766400400000.0},
				{"id": "m3", "content": "new match", "from": "8:orgid:a", "imdisplayname": "Ana", "originalarrivaltime": 1766400300000.0},
			},
			"_metadata": map[string]any{
				"backwardLink": m.base + "/chat/v1/users/ME/conversations/19%3Aa%40unq.gbl.spaces/messages?syncState=older",
			},
		})
	}))
	cfg := testConfig(m)
	cfg.DataDir = t.TempDir()
	seedToken(t, cfg, TokenDocument{RefreshToken: "refresh-0", ClientID: DefaultClientID})
	client := NewClient(cfg)
	ctx := context.Background()

	result, err := client.QueryMessages(ctx, "19:a@unq.gbl.spaces", MessageQuery{Limit: 1, FromMRI: "8:orgid:a"})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Messages) != 1 || result.Messages[0].ID != "m3" || result.Scanned != 2 || result.Truncated {
		t.Fatalf("unexpected filtered result: %+v", result)
	}

	result, err = client.QueryMessages(ctx, "19:a@unq.gbl.spaces", MessageQuery{Limit: 2, FromMRI: "8:orgid:a", ScanLimit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Messages) != 1 || !result.Truncated || result.Scanned != 2 {
		t.Fatalf("expected truncated scan: %+v", result)
	}

	result, err = client.QueryMessages(ctx, "19:a@unq.gbl.spaces", MessageQuery{Limit: 2, FromMRI: "8:orgid:a", ScanLimit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Messages) != 2 || result.Messages[0].ID != "m2" || result.Messages[1].ID != "m3" || result.Truncated {
		t.Fatalf("expected chronological matches: %+v", result)
	}

	unfiltered, err := client.Messages(ctx, "19:a@unq.gbl.spaces", MessageOptions{Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(unfiltered) != 1 || unfiltered[0].ID != "m4" {
		t.Fatalf("unexpected unfiltered messages: %+v", unfiltered)
	}
}
