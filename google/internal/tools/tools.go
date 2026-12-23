package tools

import (
	"context"
	"errors"
	"time"

	toolkitmcp "github.com/eduvhc/toolkit/mcp"

	"github.com/eduvhc/gws-mcp/internal/gws"
	"github.com/eduvhc/toolkit/clock"
)

const (
	maxResultBytes = 14 << 10
	parallelCalls  = 5
)

type Tools struct {
	gws      *gws.Client
	location *time.Location
	now      func() time.Time
}

func New(client *gws.Client, location *time.Location) *Tools {
	return &Tools{gws: client, location: location, now: time.Now}
}

func Register(server *toolkitmcp.Server, t *Tools) {
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{Name: "mail_search", Description: "Search Gmail and list matching messages with sender, subject, date and snippet."}, t.mailSearch)
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{Name: "mail_read", Description: "Read a Gmail thread as plain text, without quoted replies."}, t.mailRead)
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{Name: "mail_draft", Description: "Create or update a Gmail draft, as a reply when thread_id is set.", Write: true}, t.mailDraft)
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{Name: "mail_send", Description: "Send a Gmail draft.", Write: true}, t.mailSend)
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{Name: "mail_label", Description: "Archive, mark read or unread, trash or relabel a Gmail thread.", Write: true, Destructive: true}, t.mailLabel)
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{Name: "calendar_events", Description: "List Google Calendar events in a date range across the user's calendars."}, t.calendarEvents)
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{Name: "calendar_write", Description: "Create or change a Google Calendar event, or answer an invitation.", Write: true}, t.calendarWrite)
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{Name: "drive_search", Description: "Find Google Drive files by name or text."}, t.driveSearch)
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{Name: "drive_read", Description: "Read a Drive file's text: Docs as text, Sheets as CSV."}, t.driveRead)
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{Name: "doc_write", Description: "Create a Google Doc or append text to one.", Write: true}, t.docWrite)
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{Name: "tasks_list", Description: "List open Google Tasks across all lists."}, t.tasksList)
	toolkitmcp.AddTool(server, toolkitmcp.ToolSpec{Name: "tasks_write", Description: "Create, change or complete a Google Task.", Write: true}, t.tasksWrite)
}

func ErrorText(err error) string {
	var apiErr *gws.APIError
	if errors.Is(err, gws.ErrSignIn) || errors.As(err, &apiErr) {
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
		return time.Time{}, toolkitmcp.Faultf("%s", err.Error())
	}
	return day, nil
}

func (t *Tools) local(value string) string {
	return clock.Local(value, t.location, "2006-01-02 15:04")
}
