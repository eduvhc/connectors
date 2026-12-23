package mcp

import (
	"context"
	"slices"
	"strings"

	"github.com/eduvhc/connectors/google/client"
	"github.com/eduvhc/connectors/kit/command"
	"github.com/eduvhc/connectors/kit/mcpserver"
)

type mailLabelInput struct {
	ThreadIDs []string `json:"thread_ids" jsonschema:"thread ids from mail_search"`
	Action    string   `json:"action,omitempty" jsonschema:"archive, read, unread, star, unstar, trash or untrash"`
	Add       []string `json:"add,omitempty" jsonschema:"label names to add"`
	Remove    []string `json:"remove,omitempty" jsonschema:"label names to remove"`
}

type mailLabelOutput struct {
	Changed int `json:"changed"`
}

var actionLabels = map[string][2][]string{
	"archive": {nil, {"INBOX"}},
	"read":    {nil, {"UNREAD"}},
	"unread":  {{"UNREAD"}, nil},
	"star":    {{"STARRED"}, nil},
	"unstar":  {nil, {"STARRED"}},
}

func (t *Tools) mailLabel(ctx context.Context, input mailLabelInput) (mailLabelOutput, error) {
	var ids []string
	for _, id := range input.ThreadIDs {
		if id = strings.TrimSpace(id); id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 || len(ids) > 50 {
		return mailLabelOutput{}, mcpserver.Faultf("thread_ids needs 1 to 50 ids")
	}
	action := strings.ToLower(strings.TrimSpace(input.Action))
	if action == "trash" || action == "untrash" {
		_, err := command.Parallel(ctx, ids, parallelCalls, func(ctx context.Context, id string) (struct{}, error) {
			return struct{}{}, t.gws.Do(ctx, client.Call{Service: "gmail", Resource: "users", SubResource: "threads", Method: action,
				Params: map[string]any{"userId": "me", "id": id, "fields": "id"}}, nil)
		})
		return mailLabelOutput{Changed: len(ids)}, err
	}
	add, remove := []string{}, []string{}
	if action != "" {
		labels, ok := actionLabels[action]
		if !ok {
			return mailLabelOutput{}, mcpserver.Faultf("action must be archive, read, unread, star, unstar, trash or untrash")
		}
		add, remove = append(add, labels[0]...), append(remove, labels[1]...)
	}
	if len(input.Add)+len(input.Remove) > 0 {
		resolved, err := t.labelIDs(ctx, append(slices.Clone(input.Add), input.Remove...))
		if err != nil {
			return mailLabelOutput{}, err
		}
		add = append(add, resolved[:len(input.Add)]...)
		remove = append(remove, resolved[len(input.Add):]...)
	}
	if len(add)+len(remove) == 0 {
		return mailLabelOutput{}, mcpserver.Faultf("give an action, add or remove")
	}
	_, err := command.Parallel(ctx, ids, parallelCalls, func(ctx context.Context, id string) (struct{}, error) {
		return struct{}{}, t.gws.Do(ctx, client.Call{Service: "gmail", Resource: "users", SubResource: "threads", Method: "modify",
			Params: map[string]any{"userId": "me", "id": id, "fields": "id"},
			Body:   map[string]any{"addLabelIds": add, "removeLabelIds": remove}}, nil)
	})
	return mailLabelOutput{Changed: len(ids)}, err
}

func (t *Tools) labelIDs(ctx context.Context, names []string) ([]string, error) {
	var listed struct {
		Labels []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"labels"`
	}
	if err := t.gws.Do(ctx, client.Call{Service: "gmail", Resource: "users", SubResource: "labels", Method: "list",
		Params: map[string]any{"userId": "me", "fields": "labels(id,name)"}}, &listed); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(names))
	for _, name := range names {
		found := ""
		for _, label := range listed.Labels {
			if strings.EqualFold(label.Name, strings.TrimSpace(name)) || label.ID == strings.TrimSpace(name) {
				found = label.ID
				break
			}
		}
		if found == "" {
			return nil, mcpserver.Faultf("no Gmail label named %q", name)
		}
		ids = append(ids, found)
	}
	return ids, nil
}
