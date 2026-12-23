package mcp

import (
	"context"
	"errors"
	"time"

	"github.com/eduvhc/connectors/kit/mcpserver"

	"github.com/eduvhc/connectors/google/client"
	"github.com/eduvhc/connectors/kit/clock"
)

const (
	maxResultBytes = 14 << 10
	parallelCalls  = 5
)

type Tools struct {
	gws      *client.Client
	location *time.Location
	now      func() time.Time
}

func New(client *client.Client, location *time.Location) *Tools {
	return &Tools{gws: client, location: location, now: time.Now}
}

func Register(server *mcpserver.Server, t *Tools) {
	mcpserver.AddTool(server, mcpserver.ToolSpec{Name: "mail_search", Description: "Search Gmail and list matching messages with sender, subject, date and snippet."}, t.mailSearch)
	mcpserver.AddTool(server, mcpserver.ToolSpec{Name: "mail_read", Description: "Read a Gmail thread as plain text, without quoted replies."}, t.mailRead)
	mcpserver.AddTool(server, mcpserver.ToolSpec{Name: "mail_draft", Description: "Create or update a Gmail draft, as a reply when thread_id is set.", Write: true}, t.mailDraft)
	mcpserver.AddTool(server, mcpserver.ToolSpec{Name: "mail_send", Description: "Send a Gmail draft.", Write: true}, t.mailSend)
	mcpserver.AddTool(server, mcpserver.ToolSpec{Name: "mail_label", Description: "Archive, mark read or unread, trash or relabel a Gmail thread.", Write: true, Destructive: true}, t.mailLabel)
	mcpserver.AddTool(server, mcpserver.ToolSpec{Name: "calendar_events", Description: "List Google Calendar events in a date range across the user's calendars."}, t.calendarEvents)
	mcpserver.AddTool(server, mcpserver.ToolSpec{Name: "calendar_write", Description: "Create or change a Google Calendar event, or answer an invitation.", Write: true}, t.calendarWrite)
	mcpserver.AddTool(server, mcpserver.ToolSpec{Name: "drive_search", Description: "Find Google Drive files by name or text."}, t.driveSearch)
	mcpserver.AddTool(server, mcpserver.ToolSpec{Name: "drive_read", Description: "Read a Drive file's text: Docs as text, Sheets as CSV."}, t.driveRead)
	mcpserver.AddTool(server, mcpserver.ToolSpec{Name: "doc_write", Description: "Create a Google Doc or append text to one.", Write: true}, t.docWrite)
	mcpserver.AddTool(server, mcpserver.ToolSpec{Name: "tasks_list", Description: "List open Google Tasks across all lists."}, t.tasksList)
	mcpserver.AddTool(server, mcpserver.ToolSpec{Name: "tasks_write", Description: "Create, change or complete a Google Task.", Write: true}, t.tasksWrite)
}

func ErrorText(err error) string {
	var apiErr *client.APIError
	if errors.Is(err, client.ErrSignIn) || errors.As(err, &apiErr) {
		return err.Error()
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "Google took too long to answer; try again"
	}
	return "the Google request failed"
}

func (t *Tools) day(value string) (time.Time, error) {
	day, err := clock.Day(value, t.location, t.now())
	if err != nil {
		return time.Time{}, mcpserver.Faultf("%s", err.Error())
	}
	return day, nil
}

func (t *Tools) local(value string) string {
	return clock.Local(value, t.location, "2006-01-02 15:04")
}
