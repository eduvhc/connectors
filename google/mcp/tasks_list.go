package mcp

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/eduvhc/connectors/kit/mcpserver"

	"github.com/eduvhc/connectors/google/client"
	"github.com/eduvhc/connectors/kit/command"
	"github.com/eduvhc/connectors/kit/text"
)

type tasksListInput struct {
	DueBefore   string `json:"due_before,omitempty" jsonschema:"only tasks due on or before this day: today, tomorrow or YYYY-MM-DD"`
	IncludeDone bool   `json:"include_done,omitempty" jsonschema:"include completed tasks"`
}

type taskItem struct {
	ID    string `json:"id"`
	List  string `json:"list,omitempty"`
	Title string `json:"title"`
	Due   string `json:"due,omitempty"`
	Notes string `json:"notes,omitempty"`
	Done  bool   `json:"done,omitempty"`
}

type tasksListOutput struct {
	Tasks     []taskItem `json:"tasks"`
	Truncated bool       `json:"truncated,omitempty"`
}

type taskList struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

func (t *Tools) tasksList(ctx context.Context, input tasksListInput) (tasksListOutput, error) {
	var dueBefore string
	if strings.TrimSpace(input.DueBefore) != "" {
		day, err := t.day(input.DueBefore)
		if err != nil {
			return tasksListOutput{}, mcpserver.Faultf("due_before must be today, tomorrow or YYYY-MM-DD")
		}
		dueBefore = day.Format("2006-01-02")
	}
	var lists struct {
		Items []taskList `json:"items"`
	}
	if err := t.gws.Do(ctx, client.Call{Service: "tasks", Resource: "tasklists", Method: "list",
		Params: map[string]any{"maxResults": 100, "fields": "items(id,title)"}}, &lists); err != nil {
		return tasksListOutput{}, err
	}
	results, err := command.Parallel(ctx, lists.Items, parallelCalls, func(ctx context.Context, list taskList) ([]taskItem, error) {
		params := map[string]any{"tasklist": list.ID, "showCompleted": input.IncludeDone, "showHidden": input.IncludeDone,
			"maxResults": 100, "fields": "items(id,title,notes,due,status)"}
		if dueBefore != "" {
			params["dueMax"] = dueBefore + "T23:59:59.000Z"
		}
		var listed struct {
			Items []struct {
				ID     string `json:"id"`
				Title  string `json:"title"`
				Notes  string `json:"notes"`
				Due    string `json:"due"`
				Status string `json:"status"`
			} `json:"items"`
		}
		if err := t.gws.Do(ctx, client.Call{Service: "tasks", Resource: "tasks", Method: "list", Params: params}, &listed); err != nil {
			return nil, err
		}
		items := make([]taskItem, 0, len(listed.Items))
		for _, task := range listed.Items {
			if strings.TrimSpace(task.Title) == "" {
				continue
			}
			item := taskItem{ID: task.ID, Title: text.Cut(task.Title, 160), Notes: text.Cut(task.Notes, 200), Done: task.Status == "completed"}
			if len(lists.Items) > 1 {
				item.List = list.ID + ":" + list.Title
			}
			if parsed, err := time.Parse(time.RFC3339, task.Due); err == nil {
				item.Due = parsed.UTC().Format("2006-01-02")
			}
			items = append(items, item)
		}
		return items, nil
	})
	if err != nil {
		return tasksListOutput{}, err
	}
	all := []taskItem{}
	for _, items := range results {
		all = append(all, items...)
	}
	sort.SliceStable(all, func(i, j int) bool {
		if (all[i].Due == "") != (all[j].Due == "") {
			return all[i].Due != ""
		}
		return all[i].Due < all[j].Due
	})
	return mcpserver.Fit(all, maxResultBytes, false, func(kept []taskItem, truncated bool) tasksListOutput {
		return tasksListOutput{Tasks: kept, Truncated: truncated}
	}), nil
}
