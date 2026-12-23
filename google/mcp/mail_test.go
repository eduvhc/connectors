package mcp

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
)

func TestMailSearchFetchesHeadersAndTrims(t *testing.T) {
	fake, session := newHarness(t, map[string]func(fakeCall) string{
		"gmail.users.messages.list": func(fakeCall) string {
			return `{"messages":[{"id":"m1"},{"id":"m2"}],"resultSizeEstimate":40}`
		},
		"gmail.users.messages.get": func(c fakeCall) string {
			id := c.Params["id"].(string)
			return `{"id":"` + id + `","threadId":"t-` + id + `","labelIds":["INBOX","UNREAD"],"snippet":"Ol&aacute; ` + strings.Repeat("x", 300) + `",
				"payload":{"headers":[{"name":"From","value":"\"Ana Silva\" <ana@x.pt>"},{"name":"Subject","value":"Jantar"},{"name":"Date","value":"Tue, 23 Dec 2026 09:15:00 +0000"}]}}`
		},
	})
	text, isError := call(t, session, "mail_search", map[string]any{"limit": "2"})
	if isError {
		t.Fatal(text)
	}
	out := decode[mailSearchOutput](t, text)
	if out.Total != 40 || len(out.Messages) != 2 {
		t.Fatalf("out = %+v", out)
	}
	first := out.Messages[0]
	if first.From != "Ana Silva" || first.Date != "2026-12-23 09:15" || !first.Unread || first.Thread != "t-m1" || !strings.HasPrefix(first.Snippet, "Olá") || len([]rune(first.Snippet)) > 141 {
		t.Fatalf("first = %+v", first)
	}
	list := fake.find("gmail.users.messages.list")[0]
	if list.Params["q"] != "in:inbox" || list.Params["maxResults"] != float64(2) || list.Params["userId"] != "me" {
		t.Fatalf("list params = %+v", list.Params)
	}
	if get := fake.find("gmail.users.messages.get")[0]; get.Params["format"] != "metadata" {
		t.Fatalf("get params = %+v", get.Params)
	}
}

func TestMailReadPrefersPlainTextAndDropsQuotes(t *testing.T) {
	_, session := newHarness(t, map[string]func(fakeCall) string{
		"gmail.users.threads.get": func(fakeCall) string {
			return `{"messages":[
				{"id":"a","payload":{"headers":[{"name":"Subject","value":"Plan"},{"name":"From","value":"Ana <a@x.pt>"}],"mimeType":"multipart/alternative","parts":[
					{"mimeType":"text/plain","body":{"data":"` + encode("Sim, combinado.\r\n\r\nOn Mon, 22 Dec 2026 Eduardo <e@x.pt> wrote:\r\n> old") + `"}},
					{"mimeType":"text/html","body":{"data":"` + encode("<p>ignored</p>") + `"}}]}},
				{"id":"b","payload":{"headers":[{"name":"From","value":"Eduardo <e@x.pt>"}],"mimeType":"text/html","body":{"data":"` + encode("<div>Ótimo<br>até já</div><div class=\"gmail_quote\">quoted</div>") + `"}}}]}`
		},
	})
	text, isError := call(t, session, "mail_read", map[string]any{"thread_id": "t1"})
	if isError {
		t.Fatal(text)
	}
	out := decode[mailReadOutput](t, text)
	if out.Subject != "Plan" || len(out.Messages) != 2 || out.Messages[0].Text != "Sim, combinado." || out.Messages[1].Text != "Ótimo\naté já" {
		t.Fatalf("out = %+v", out)
	}
	if text, isError := call(t, session, "mail_read", map[string]any{}); !isError || !strings.Contains(text, "thread_id") {
		t.Fatalf("missing id = %v %s", isError, text)
	}
}

func TestMailDraftReplyBuildsHeaders(t *testing.T) {
	fake, session := newHarness(t, map[string]func(fakeCall) string{
		"gmail.users.threads.get": func(fakeCall) string {
			return `{"messages":[{"labelIds":["INBOX"],"payload":{"headers":[{"name":"From","value":"Ana <a@x.pt>"},{"name":"Subject","value":"Jantar"},{"name":"Message-ID","value":"<id@x>"}]}}]}`
		},
		"gmail.users.drafts.create": func(fakeCall) string { return `{"id":"d1"}` },
	})
	text, isError := call(t, session, "mail_draft", map[string]any{"thread_id": "t1", "body": "Pode ser às 20h.\nAbraço"})
	if isError {
		t.Fatal(text)
	}
	out := decode[mailDraftOutput](t, text)
	if out.DraftID != "d1" || out.To != "Ana <a@x.pt>" || out.Subject != "Re: Jantar" {
		t.Fatalf("out = %+v", out)
	}
	message := fake.find("gmail.users.drafts.create")[0].Body["message"].(map[string]any)
	raw, _ := base64.RawURLEncoding.DecodeString(message["raw"].(string))
	if message["threadId"] != "t1" || !strings.Contains(string(raw), "In-Reply-To: <id@x>\r\n") || !strings.Contains(string(raw), "To: Ana <a@x.pt>\r\n") {
		t.Fatalf("raw = %q", raw)
	}
	if text, isError := call(t, session, "mail_draft", map[string]any{"body": "x"}); !isError || !strings.Contains(text, "to is required") {
		t.Fatalf("no recipient = %v %s", isError, text)
	}
}

func TestMailLabelActions(t *testing.T) {
	fake, session := newHarness(t, map[string]func(fakeCall) string{
		"gmail.users.threads.modify": func(fakeCall) string { return `{"id":"x"}` },
		"gmail.users.threads.trash":  func(fakeCall) string { return `{"id":"x"}` },
		"gmail.users.labels.list":    func(fakeCall) string { return `{"labels":[{"id":"Label_7","name":"Receipts"}]}` },
	})
	if text, isError := call(t, session, "mail_label", map[string]any{"thread_ids": []string{"t1", "t2"}, "action": "archive", "add": []string{"receipts"}}); isError {
		t.Fatal(text)
	}
	modify := fake.find("gmail.users.threads.modify")
	if len(modify) != 2 || fmt.Sprint(modify[0].Body["removeLabelIds"]) != "[INBOX]" || fmt.Sprint(modify[0].Body["addLabelIds"]) != "[Label_7]" {
		t.Fatalf("modify = %+v", modify)
	}
	if text, isError := call(t, session, "mail_label", map[string]any{"thread_ids": []string{"t1"}, "action": "trash"}); isError {
		t.Fatal(text)
	}
	if len(fake.find("gmail.users.threads.trash")) != 1 {
		t.Fatal("trash not called")
	}
	if text, isError := call(t, session, "mail_label", map[string]any{"thread_ids": []string{"t1"}, "action": "delete"}); !isError || !strings.Contains(text, "action must be") {
		t.Fatalf("delete = %v %s", isError, text)
	}
}
