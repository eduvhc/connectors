package mcp

import (
	"context"
	"encoding/base64"
	"mime"
	"slices"
	"strings"

	"github.com/eduvhc/connectors/google/client"
	"github.com/eduvhc/connectors/kit/mcpserver"
)

type mailDraftInput struct {
	To       string `json:"to,omitempty" jsonschema:"recipients, comma separated; defaults to the sender when replying"`
	Cc       string `json:"cc,omitempty"`
	Subject  string `json:"subject,omitempty" jsonschema:"defaults to Re: the thread's subject when replying"`
	Body     string `json:"body" jsonschema:"plain text"`
	ThreadID string `json:"thread_id,omitempty" jsonschema:"reply in this thread"`
	DraftID  string `json:"draft_id,omitempty" jsonschema:"update this draft instead of creating one"`
}

type mailDraftOutput struct {
	DraftID string `json:"draft_id"`
	To      string `json:"to"`
	Subject string `json:"subject"`
}

func (t *Tools) mailDraft(ctx context.Context, input mailDraftInput) (mailDraftOutput, error) {
	if strings.TrimSpace(input.Body) == "" {
		return mailDraftOutput{}, mcpserver.Faultf("body is required")
	}
	to, subject := strings.TrimSpace(input.To), strings.TrimSpace(input.Subject)
	var inReplyTo string
	threadID := strings.TrimSpace(input.ThreadID)
	if threadID != "" {
		var thread struct {
			Messages []message `json:"messages"`
		}
		err := t.gws.Do(ctx, client.Call{Service: "gmail", Resource: "users", SubResource: "threads", Method: "get",
			Params: map[string]any{"userId": "me", "id": threadID, "format": "metadata",
				"metadataHeaders": []string{"From", "Reply-To", "Subject", "Message-ID"}, "fields": "messages(labelIds,payload/headers)"}}, &thread)
		if err != nil {
			return mailDraftOutput{}, err
		}
		for index := len(thread.Messages) - 1; index >= 0; index-- {
			m := thread.Messages[index]
			if slices.Contains(m.LabelIDs, "SENT") && index > 0 {
				continue
			}
			if to == "" {
				to = headerValue(m.Payload.Headers, "Reply-To")
				if to == "" {
					to = headerValue(m.Payload.Headers, "From")
				}
			}
			if subject == "" {
				subject = headerValue(m.Payload.Headers, "Subject")
				if !strings.HasPrefix(strings.ToLower(subject), "re:") {
					subject = "Re: " + subject
				}
			}
			inReplyTo = headerValue(m.Payload.Headers, "Message-ID")
			break
		}
	}
	if to == "" {
		return mailDraftOutput{}, mcpserver.Faultf("to is required when not replying")
	}
	raw := rawMessage(to, strings.TrimSpace(input.Cc), subject, inReplyTo, input.Body)
	msg := map[string]any{"raw": raw}
	if threadID != "" {
		msg["threadId"] = threadID
	}
	call := client.Call{Service: "gmail", Resource: "users", SubResource: "drafts", Method: "create",
		Params: map[string]any{"userId": "me", "fields": "id"}, Body: map[string]any{"message": msg}}
	if id := strings.TrimSpace(input.DraftID); id != "" {
		call.Method = "update"
		call.Params = map[string]any{"userId": "me", "id": id, "fields": "id"}
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := t.gws.Do(ctx, call, &created); err != nil {
		return mailDraftOutput{}, err
	}
	return mailDraftOutput{DraftID: created.ID, To: to, Subject: subject}, nil
}

func rawMessage(to, cc, subject, inReplyTo, body string) string {
	var b strings.Builder
	b.WriteString("To: " + to + "\r\n")
	if cc != "" {
		b.WriteString("Cc: " + cc + "\r\n")
	}
	b.WriteString("Subject: " + mime.QEncoding.Encode("utf-8", subject) + "\r\n")
	if inReplyTo != "" {
		b.WriteString("In-Reply-To: " + inReplyTo + "\r\nReferences: " + inReplyTo + "\r\n")
	}
	b.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: base64\r\n\r\n")
	b.WriteString(base64.StdEncoding.EncodeToString([]byte(strings.ReplaceAll(body, "\n", "\r\n"))))
	return base64.RawURLEncoding.EncodeToString([]byte(b.String()))
}
