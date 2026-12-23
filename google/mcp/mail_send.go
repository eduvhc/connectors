package mcp

import (
	"context"
	"strings"

	"github.com/eduvhc/connectors/google/client"
	"github.com/eduvhc/connectors/kit/mcpserver"
)

type mailSendInput struct {
	DraftID string `json:"draft_id" jsonschema:"draft id from mail_draft"`
}

type mailSendOutput struct {
	MessageID string `json:"message_id"`
	Thread    string `json:"thread"`
}

func (t *Tools) mailSend(ctx context.Context, input mailSendInput) (mailSendOutput, error) {
	if strings.TrimSpace(input.DraftID) == "" {
		return mailSendOutput{}, mcpserver.Faultf("draft_id is required")
	}
	var sent struct {
		ID       string `json:"id"`
		ThreadID string `json:"threadId"`
	}
	err := t.gws.Do(ctx, client.Call{Service: "gmail", Resource: "users", SubResource: "drafts", Method: "send",
		Params: map[string]any{"userId": "me", "fields": "id,threadId"}, Body: map[string]any{"id": strings.TrimSpace(input.DraftID)}}, &sent)
	return mailSendOutput{MessageID: sent.ID, Thread: sent.ThreadID}, err
}
