package mcp

import (
	"context"
	"strings"
	"time"

	"github.com/eduvhc/connectors/google/client"
	"github.com/eduvhc/connectors/kit/mcpserver"
)

type tasksWriteInput struct {
	TaskID string `json:"task_id,omitempty" jsonschema:"change this task; omit to create one"`
	ListID string `json:"list_id,omitempty" jsonschema:"default the main list"`
	Title  string `json:"title,omitempty"`
	Notes  string `json:"notes,omitempty"`
	Due    string `json:"due,omitempty" jsonschema:"today, tomorrow or YYYY-MM-DD"`
	Done   *bool  `json:"done,omitempty" jsonschema:"true completes, false reopens"`
}

type tasksWriteOutput struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Due   string `json:"due,omitempty"`
	Done  bool   `json:"done,omitempty"`
}

func (t *Tools) tasksWrite(ctx context.Context, input tasksWriteInput) (tasksWriteOutput, error) {
	list := firstNonEmpty(input.ListID, "@default")
	if index := strings.Index(list, ":"); index > 0 {
		list = list[:index]
	}
	body := map[string]any{}
	if s := strings.TrimSpace(input.Title); s != "" {
		body["title"] = s
	}
	if s := strings.TrimSpace(input.Notes); s != "" {
		body["notes"] = s
	}
	if strings.TrimSpace(input.Due) != "" {
		day, err := t.day(input.Due)
		if err != nil {
			return tasksWriteOutput{}, mcpserver.Faultf("due must be today, tomorrow or YYYY-MM-DD")
		}
		body["due"] = day.Format("2006-01-02") + "T00:00:00.000Z"
	}
	if input.Done != nil {
		if *input.Done {
			body["status"] = "completed"
		} else {
			body["status"] = "needsAction"
			body["completed"] = nil
		}
	}
	call := client.Call{Service: "tasks", Resource: "tasks", Body: body}
	if id := strings.TrimSpace(input.TaskID); id != "" {
		if len(body) == 0 {
			return tasksWriteOutput{}, mcpserver.Faultf("nothing to change")
		}
		call.Method = "patch"
		call.Params = map[string]any{"tasklist": list, "task": id, "fields": "id,title,due,status"}
	} else {
		if body["title"] == nil {
			return tasksWriteOutput{}, mcpserver.Faultf("title is required to create a task")
		}
		call.Method = "insert"
		call.Params = map[string]any{"tasklist": list, "fields": "id,title,due,status"}
	}
	var written struct {
		ID     string `json:"id"`
		Title  string `json:"title"`
		Due    string `json:"due"`
		Status string `json:"status"`
	}
	if err := t.gws.Do(ctx, call, &written); err != nil {
		return tasksWriteOutput{}, err
	}
	output := tasksWriteOutput{ID: written.ID, Title: written.Title, Done: written.Status == "completed"}
	if parsed, err := time.Parse(time.RFC3339, written.Due); err == nil {
		output.Due = parsed.UTC().Format("2006-01-02")
	}
	return output, nil
}
