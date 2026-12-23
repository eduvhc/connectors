package tools

import (
	"context"
	"strings"

	toolkitmcp "github.com/eduvhc/toolkit/mcp"

	"github.com/eduvhc/gws-mcp/internal/gws"
	"github.com/eduvhc/toolkit/text"
)

type mailReadInput struct {
	ThreadID string `json:"thread_id" jsonschema:"thread id from mail_search"`
	MaxChars int    `json:"max_chars,omitempty" jsonschema:"characters per message, default 2000, max 8000"`
}

type mailReadItem struct {
	ID   string `json:"id"`
	From string `json:"from"`
	To   string `json:"to,omitempty"`
	Date string `json:"date"`
	Text string `json:"text"`
}

type mailReadOutput struct {
	Subject   string         `json:"subject"`
	Messages  []mailReadItem `json:"messages"`
	Truncated bool           `json:"truncated,omitempty"`
}

func (t *Tools) mailRead(ctx context.Context, input mailReadInput) (mailReadOutput, error) {
	if strings.TrimSpace(input.ThreadID) == "" {
		return mailReadOutput{}, toolkitmcp.Faultf("thread_id is required")
	}
	maxChars := toolkitmcp.Limit(input.MaxChars, 2000, 8000)
	var thread struct {
		Messages []message `json:"messages"`
	}
	err := t.gws.Do(ctx, gws.Call{Service: "gmail", Resource: "users", SubResource: "threads", Method: "get",
		Params: map[string]any{"userId": "me", "id": strings.TrimSpace(input.ThreadID), "format": "full",
			"fields": "messages(id,payload(mimeType,headers,body/data,parts(mimeType,body/data,parts(mimeType,body/data,parts(mimeType,body/data)))))"}}, &thread)
	if err != nil {
		return mailReadOutput{}, err
	}
	var subject string
	messages := make([]mailReadItem, 0, len(thread.Messages))
	for _, m := range thread.Messages {
		if subject == "" {
			subject = headerValue(m.Payload.Headers, "Subject")
		}
		messages = append(messages, mailReadItem{
			ID:   m.ID,
			From: shortAddress(headerValue(m.Payload.Headers, "From")),
			To:   text.Cut(headerValue(m.Payload.Headers, "To"), 120),
			Date: t.mailDate(headerValue(m.Payload.Headers, "Date")),
			Text: text.Cut(text.StripQuoted(bodyText(m.Payload)), maxChars),
		})
	}
	return toolkitmcp.Fit(messages, maxResultBytes, true, func(kept []mailReadItem, truncated bool) mailReadOutput {
		return mailReadOutput{Subject: subject, Messages: kept, Truncated: truncated}
	}), nil
}
