package client

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestConversationsAndChatsPagination(t *testing.T) {
	m := newTestMicrosoft(t)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/chat/v1/users/ME/conversations" {
			if r.Header.Get("Authentication") != "skypetoken=skype-token" {
				http.Error(w, "bad skype token", http.StatusUnauthorized)
				return
			}
			if r.Header.Get("x-ms-client-version") != DefaultClientVersion {
				http.Error(w, "missing client version", http.StatusBadRequest)
				return
			}
			if r.URL.Query().Get("syncState") == "older" {
				writeTestJSON(w, map[string]any{
					"conversations": []map[string]any{
						{"id": "19:b@unq.gbl.spaces", "type": "Conversation", "threadProperties": map[string]any{"topic": "Second chat"}},
					},
					"_metadata": map[string]any{},
				})
				return
			}
			writeTestJSON(w, map[string]any{
				"conversations": []map[string]any{
					{
						"id":               "19:c@thread.tacv2",
						"type":             "Conversation",
						"threadProperties": map[string]any{"spaceThreadTopic": "Channel topic"},
					},
					{
						"id":               "19:a@unq.gbl.spaces",
						"type":             "Conversation",
						"threadProperties": map[string]any{"topic": "First chat", "threadType": "chat"},
						"memberProperties": []map[string]any{{"displayName": "Bo"}, {"displayName": "Ana"}},
						"lastMessage":      map[string]any{"id": "m1", "content": "<p>hello <b>there</b></p>", "from": "8:orgid:ana", "imdisplayname": "Ana", "originalarrivaltime": 1766400000000.0, "messagetype": "RichText/Html"},
					},
				},
				"_metadata": map[string]any{
					"backwardLink": m.base + "/chat/v1/users/ME/conversations?view=msnp24Equivalent&pageSize=200&syncState=older",
				},
			})
			return
		}
		http.NotFound(w, r)
	})
	m.setHandler(handler)
	cfg := testConfig(m)
	cfg.DataDir = t.TempDir()
	seedToken(t, cfg, TokenDocument{RefreshToken: "refresh-0", ClientID: DefaultClientID})
	client := NewClient(cfg)
	chats, err := client.Chats(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(chats) != 2 || chats[0].ID != "19:a@unq.gbl.spaces" || chats[1].ID != "19:b@unq.gbl.spaces" {
		t.Fatalf("unexpected chats: %+v", chats)
	}
	if chats[0].Topic != "First chat" || len(chats[0].Members) != 2 || chats[0].Members[0] != "Ana" {
		t.Fatalf("conversation fields missing: %+v", chats[0])
	}
	if chats[0].LastMessage == nil || chats[0].LastMessage.Text != "hello there" || chats[0].LastMessage.SenderName != "Ana" {
		t.Fatalf("last message preview: %+v", chats[0].LastMessage)
	}
	conversations, err := client.Conversations(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(conversations) != 1 || conversations[0].Kind != "channel" {
		t.Fatalf("unexpected conversations: %+v", conversations)
	}
}

func TestMessagesPaginationThreadAndFields(t *testing.T) {
	m := newTestMicrosoft(t)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conversation := "19:a@unq.gbl.spaces;messageid=root"
		if !strings.Contains(r.URL.Path, conversation) {
			http.Error(w, "unexpected path "+r.URL.Path, http.StatusNotFound)
			return
		}
		if r.URL.Query().Get("syncState") == "older" {
			writeTestJSON(w, map[string]any{
				"messages": []map[string]any{
					{"id": "m1", "content": "oldest", "from": "8:orgid:b", "imdisplayname": "Bo", "originalarrivaltime": "2026-12-22T10:00:00Z", "messagetype": "Text"},
				},
				"_metadata": map[string]any{},
			})
			return
		}
		writeTestJSON(w, map[string]any{
			"messages": []map[string]any{
				{"id": "m3", "content": "<p>newest <b>one</b></p>", "from": map[string]any{"mri": "8:orgid:a", "displayName": "Ana"}, "originalarrivaltime": 1766400300000.0, "messagetype": "RichText/Html", "sequenceId": 3},
				{"id": "m2", "content": "middle", "from": "8:orgid:c", "imdisplayname": "Cid", "composetime": "2026-12-22T10:01:00Z", "messagetype": "Text", "sequenceId": 2, "replyCount": 4},
			},
			"_metadata": map[string]any{
				"backwardLink": m.base + "/chat/v1/users/ME/conversations/19%3Aa%40unq.gbl.spaces%3Bmessageid%3Droot/messages?syncState=older",
			},
		})
	})
	m.setHandler(handler)
	cfg := testConfig(m)
	cfg.DataDir = t.TempDir()
	seedToken(t, cfg, TokenDocument{RefreshToken: "refresh-0", ClientID: DefaultClientID})
	client := NewClient(cfg)
	messages, err := client.Messages(context.Background(), "19:a@unq.gbl.spaces", MessageOptions{Limit: 3, ThreadRoot: "root"})
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 3 || messages[0].ID != "m1" || messages[1].ID != "m2" || messages[2].ID != "m3" {
		t.Fatalf("messages not chronological: %+v", messages)
	}
	if messages[2].Text != "newest one" || messages[2].Sender != "8:orgid:a" || messages[2].SenderName != "Ana" {
		t.Fatalf("message conversion failed: %+v", messages[2])
	}
	if messages[1].SenderName != "Cid" || messages[1].Time == "" || messages[1].SequenceID != "2" || messages[1].ReplyCount != 4 {
		t.Fatalf("message fallbacks failed: %+v", messages[1])
	}
}
