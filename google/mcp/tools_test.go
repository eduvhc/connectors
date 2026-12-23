package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eduvhc/connectors/google/client"
	"github.com/eduvhc/connectors/kit/command"
	"github.com/eduvhc/connectors/kit/mcpserver"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type fakeCall struct {
	Method string
	Params map[string]any
	Body   map[string]any
	Output string
}

type fakeRunner struct {
	mu        sync.Mutex
	calls     []fakeCall
	responses map[string]func(fakeCall) string
}

func (f *fakeRunner) Output(_ context.Context, cmd command.Command) ([]byte, error) {
	call := fakeCall{}
	var positional []string
	for index := 0; index < len(cmd.Args); index++ {
		switch cmd.Args[index] {
		case "--params":
			index++
			_ = json.Unmarshal([]byte(cmd.Args[index]), &call.Params)
		case "--json":
			index++
			_ = json.Unmarshal([]byte(cmd.Args[index]), &call.Body)
		case "--output":
			index++
			call.Output = cmd.Args[index]
		default:
			positional = append(positional, cmd.Args[index])
		}
	}
	call.Method = strings.Join(positional, ".")
	f.mu.Lock()
	f.calls = append(f.calls, call)
	respond := f.responses[call.Method]
	f.mu.Unlock()
	if respond == nil {
		return nil, fmt.Errorf("unexpected call %s", call.Method)
	}
	return []byte(respond(call)), nil
}

func (f *fakeRunner) find(method string) []fakeCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	var found []fakeCall
	for _, call := range f.calls {
		if call.Method == method {
			found = append(found, call)
		}
	}
	return found
}

func newHarness(t *testing.T, responses map[string]func(fakeCall) string) (*fakeRunner, *sdk.ClientSession) {
	t.Helper()
	fake := &fakeRunner{responses: responses}
	gwsClient := client.New("/usr/local/bin/gws", nil)
	gwsClient.Runner = fake
	lisbon, _ := time.LoadLocation("Europe/Lisbon")
	tools := New(gwsClient, lisbon)
	tools.now = func() time.Time { return time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC) }
	server := mcpserver.New(mcpserver.Options{Name: "gmcp", Version: "test", ErrorText: ErrorText})
	Register(server, tools)
	t.Setenv("TEST_TOKEN", "token")
	handler, err := server.HTTPHandler(mcpserver.HTTPOptions{TokenEnv: "TEST_TOKEN"})
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(handler)
	t.Cleanup(httpServer.Close)
	mcpClient := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil)
	clientSession, err := mcpClient.Connect(context.Background(), &sdk.StreamableClientTransport{
		Endpoint:             httpServer.URL + "/mcp",
		HTTPClient:           &http.Client{Transport: bearer{}},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = clientSession.Close() })
	return fake, clientSession
}

type bearer struct{}

func (bearer) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	clone.Header.Set("Authorization", "Bearer token")
	return http.DefaultTransport.RoundTrip(clone)
}

func call(t *testing.T, session *sdk.ClientSession, name string, arguments map[string]any) (string, bool) {
	t.Helper()
	result, err := session.CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		t.Fatal(err)
	}
	var parts []string
	for _, content := range result.Content {
		if text, ok := content.(*sdk.TextContent); ok {
			parts = append(parts, text.Text)
		}
	}
	return strings.Join(parts, ""), result.IsError
}

func decode[T any](t *testing.T, text string) T {
	t.Helper()
	var value T
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		t.Fatalf("decode %q: %v", text, err)
	}
	return value
}

func TestToolListIsSmallAndHasNoPermanentDelete(t *testing.T) {
	_, session := newHarness(t, nil)
	listed, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(listed.Tools)
	if len(encoded) > 12000 {
		t.Fatalf("tools/list is %d chars, over the 12000 budget", len(encoded))
	}
	readOnly := map[string]bool{"mail_search": true, "mail_read": true, "calendar_events": true, "drive_search": true, "drive_read": true, "tasks_list": true}
	if len(listed.Tools) != 12 {
		t.Fatalf("tools = %d", len(listed.Tools))
	}
	for _, tool := range listed.Tools {
		if strings.Contains(tool.Name, "delete") {
			t.Fatalf("tool %s deletes", tool.Name)
		}
		if tool.Annotations.ReadOnlyHint != readOnly[tool.Name] {
			t.Fatalf("%s readOnly = %v", tool.Name, tool.Annotations.ReadOnlyHint)
		}
	}
}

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

func encode(s string) string {
	return base64.URLEncoding.EncodeToString([]byte(s))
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

func TestCalendarEventsAcrossCalendars(t *testing.T) {
	fake, session := newHarness(t, map[string]func(fakeCall) string{
		"calendar.calendarList.list": func(fakeCall) string {
			return `{"items":[{"id":"me@x","summary":"Me","primary":true},{"id":"fam","summary":"Family","selected":true},{"id":"pt#holiday@group.v.calendar.google.com","selected":true},{"id":"hidden","hidden":true,"selected":true}]}`
		},
		"calendar.events.list": func(c fakeCall) string {
			if c.Params["calendarId"] == "fam" {
				return `{"items":[{"id":"f1","summary":"Jantar","start":{"dateTime":"2026-12-23T20:00:00Z"},"end":{"dateTime":"2026-12-23T22:00:00Z"},"organizer":{"email":"mae@x"},"attendees":[{"email":"me@x","self":true,"responseStatus":"needsAction"}]}]}`
			}
			return `{"items":[{"id":"p1","summary":"Dentista","start":{"dateTime":"2026-12-23T09:00:00Z"},"end":{"dateTime":"2026-12-23T09:30:00Z"},"organizer":{"self":true},"hangoutLink":"https://meet"},{"id":"gone","status":"cancelled","start":{"date":"2026-12-23"}}]}`
		},
	})
	text, isError := call(t, session, "calendar_events", map[string]any{"from": "today"})
	if isError {
		t.Fatal(text)
	}
	out := decode[calendarEventsOutput](t, text)
	if len(out.Events) != 2 || out.Events[0].ID != "p1" || !out.Events[0].Meet || out.Events[0].Organizer != "" || out.Events[0].Calendar != "" {
		t.Fatalf("out = %+v", out)
	}
	if e := out.Events[1]; e.Calendar != "Family" || e.Response != "needsAction" || e.Organizer != "mae@x" || e.Start != "2026-12-23 20:00" {
		t.Fatalf("family = %+v", e)
	}
	lists := fake.find("calendar.events.list")
	if len(lists) != 2 || lists[0].Params["timeMin"] != "2026-12-23T00:00:00Z" || lists[0].Params["timeMax"] != "2026-12-24T00:00:00Z" {
		t.Fatalf("lists = %+v", lists)
	}
}

func TestCalendarWrite(t *testing.T) {
	fake, session := newHarness(t, map[string]func(fakeCall) string{
		"calendar.events.insert": func(c fakeCall) string {
			return `{"id":"n1","summary":"Dentista","start":{"dateTime":"2026-12-30T10:00:00Z"},"end":{"dateTime":"2026-12-30T11:00:00Z"}}`
		},
		"calendar.events.get": func(fakeCall) string {
			return `{"attendees":[{"email":"ana@x","responseStatus":"accepted"},{"email":"me@x","self":true,"responseStatus":"needsAction"}]}`
		},
		"calendar.events.patch": func(fakeCall) string { return `{"id":"e1"}` },
	})
	if text, isError := call(t, session, "calendar_write", map[string]any{"summary": "Dentista", "start": "2026-12-30 10:00"}); isError {
		t.Fatal(text)
	}
	insert := fake.find("calendar.events.insert")[0]
	start := insert.Body["start"].(map[string]any)
	end := insert.Body["end"].(map[string]any)
	if start["dateTime"] != "2026-12-30T10:00:00" || end["dateTime"] != "2026-12-30T11:00:00" || start["timeZone"] != "Europe/Lisbon" || insert.Params["sendUpdates"] != "none" {
		t.Fatalf("insert = %+v", insert)
	}
	if text, isError := call(t, session, "calendar_write", map[string]any{"event_id": "e1", "response": "declined"}); isError {
		t.Fatal(text)
	}
	attendees := fake.find("calendar.events.patch")[0].Body["attendees"].([]any)
	if len(attendees) != 2 || attendees[1].(map[string]any)["responseStatus"] != "declined" || attendees[0].(map[string]any)["responseStatus"] != "accepted" {
		t.Fatalf("attendees = %+v", attendees)
	}
	if text, isError := call(t, session, "calendar_write", map[string]any{"summary": "x", "start": "2026-12-30 10:00", "end": "2026-12-30 09:00"}); !isError || !strings.Contains(text, "after start") {
		t.Fatalf("bad range = %v %s", isError, text)
	}
}

func TestDriveSearchQueryAndRead(t *testing.T) {
	fake, session := newHarness(t, map[string]func(fakeCall) string{
		"drive.files.list": func(fakeCall) string {
			return `{"files":[{"id":"d1","name":"Notas","mimeType":"application/vnd.google-apps.document","modifiedTime":"2026-12-01T10:00:00Z","webViewLink":"https://docs"}]}`
		},
		"drive.files.get": func(fakeCall) string {
			return `{"name":"Notas","mimeType":"application/vnd.google-apps.document","webViewLink":"https://docs"}`
		},
		"drive.files.export": func(c fakeCall) string {
			_ = os.WriteFile(c.Output, []byte("\ufeffLinha um\nLinha dois "+strings.Repeat("y", 100)), 0o600)
			return `{"status":"success"}`
		},
	})
	text, isError := call(t, session, "drive_search", map[string]any{"query": "Rui's notes"})
	if isError {
		t.Fatal(text)
	}
	if q := fake.find("drive.files.list")[0].Params["q"]; q != `(name contains 'Rui\'s notes' or fullText contains 'Rui\'s notes') and trashed = false` {
		t.Fatalf("q = %v", q)
	}
	if out := decode[driveSearchOutput](t, text); len(out.Files) != 1 || out.Files[0].Type != "doc" {
		t.Fatalf("out = %+v", out)
	}
	text, isError = call(t, session, "drive_read", map[string]any{"file_id": "d1", "max_chars": 20})
	if isError {
		t.Fatal(text)
	}
	out := decode[driveReadOutput](t, text)
	if !strings.HasPrefix(out.Text, "Linha um") || !out.Truncated || fake.find("drive.files.export")[0].Params["mimeType"] != "text/plain" {
		t.Fatalf("read = %+v", out)
	}
}

func TestTasks(t *testing.T) {
	fake, session := newHarness(t, map[string]func(fakeCall) string{
		"tasks.tasklists.list": func(fakeCall) string { return `{"items":[{"id":"L1","title":"My Tasks"}]}` },
		"tasks.tasks.list": func(fakeCall) string {
			return `{"items":[{"id":"t2","title":"Later"},{"id":"t1","title":"Pagar luz","due":"2026-12-23T00:00:00.000Z","status":"needsAction"},{"id":"t3","title":""}]}`
		},
		"tasks.tasks.patch": func(fakeCall) string { return `{"id":"t1","title":"Pagar luz","status":"completed"}` },
	})
	text, isError := call(t, session, "tasks_list", map[string]any{"due_before": "today"})
	if isError {
		t.Fatal(text)
	}
	out := decode[tasksListOutput](t, text)
	if len(out.Tasks) != 2 || out.Tasks[0].ID != "t1" || out.Tasks[0].Due != "2026-12-23" || out.Tasks[0].List != "" {
		t.Fatalf("out = %+v", out)
	}
	if fake.find("tasks.tasks.list")[0].Params["dueMax"] != "2026-12-23T23:59:59.000Z" {
		t.Fatalf("params = %+v", fake.find("tasks.tasks.list")[0].Params)
	}
	text, isError = call(t, session, "tasks_write", map[string]any{"task_id": "t1", "done": true})
	if isError || !decode[tasksWriteOutput](t, text).Done {
		t.Fatalf("done = %v %s", isError, text)
	}
	if fake.find("tasks.tasks.patch")[0].Params["tasklist"] != "@default" {
		t.Fatal("default list not used")
	}
}

func TestSignInErrorReachesTheModel(t *testing.T) {
	gwsClient := client.New("/usr/local/bin/gws", nil)
	gwsClient.Runner = runnerFunc(func(context.Context, command.Command) ([]byte, error) {
		return nil, &command.Error{ExitCode: 1, Stderr: "Using keyring backend: keyring\nerror[auth]: Authentication failed"}
	})
	err := gwsClient.Do(context.Background(), client.Call{Service: "gmail", Resource: "users", Method: "x"}, nil)
	if ErrorText(err) != client.ErrSignIn.Error() {
		t.Fatalf("error = %v", err)
	}
}

type runnerFunc func(context.Context, command.Command) ([]byte, error)

func (f runnerFunc) Output(ctx context.Context, cmd command.Command) ([]byte, error) {
	return f(ctx, cmd)
}
