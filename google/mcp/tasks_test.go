package mcp

import (
	"testing"
)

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
