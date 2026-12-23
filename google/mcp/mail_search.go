package mcp

import (
	"context"
	"html"
	"slices"
	"strings"

	"github.com/eduvhc/connectors/kit/mcpserver"

	"github.com/eduvhc/connectors/google/client"
	"github.com/eduvhc/connectors/kit/command"
	"github.com/eduvhc/connectors/kit/text"
)

type mailSearchInput struct {
	Query string `json:"query,omitempty" jsonschema:"Gmail search, default in:inbox"`
	Limit int    `json:"limit,omitempty" jsonschema:"messages, 1 to 25, default 10"`
}

type mailItem struct {
	ID      string `json:"id"`
	Thread  string `json:"thread"`
	From    string `json:"from"`
	Subject string `json:"subject"`
	Date    string `json:"date"`
	Snippet string `json:"snippet,omitempty"`
	Unread  bool   `json:"unread,omitempty"`
}

type mailSearchOutput struct {
	Total     int        `json:"total"`
	Messages  []mailItem `json:"messages"`
	Truncated bool       `json:"truncated,omitempty"`
}

func (t *Tools) mailSearch(ctx context.Context, input mailSearchInput) (mailSearchOutput, error) {
	query := strings.TrimSpace(input.Query)
	if query == "" {
		query = "in:inbox"
	}
	limit := mcpserver.Limit(input.Limit, 10, 25)
	var listed struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
		ResultSizeEstimate int `json:"resultSizeEstimate"`
	}
	err := t.gws.Do(ctx, client.Call{Service: "gmail", Resource: "users", SubResource: "messages", Method: "list",
		Params: map[string]any{"userId": "me", "q": query, "maxResults": limit, "fields": "messages(id),resultSizeEstimate"}}, &listed)
	if err != nil {
		return mailSearchOutput{}, err
	}
	ids := make([]string, 0, len(listed.Messages))
	for _, m := range listed.Messages {
		ids = append(ids, m.ID)
	}
	items, err := command.Parallel(ctx, ids, parallelCalls, func(ctx context.Context, id string) (mailItem, error) {
		var m message
		err := t.gws.Do(ctx, client.Call{Service: "gmail", Resource: "users", SubResource: "messages", Method: "get",
			Params: map[string]any{"userId": "me", "id": id, "format": "metadata", "metadataHeaders": []string{"From", "Subject", "Date"},
				"fields": "id,threadId,labelIds,snippet,payload/headers"}}, &m)
		if err != nil {
			return mailItem{}, err
		}
		return mailItem{
			ID:      m.ID,
			Thread:  m.ThreadID,
			From:    shortAddress(headerValue(m.Payload.Headers, "From")),
			Subject: text.Cut(headerValue(m.Payload.Headers, "Subject"), 120),
			Date:    t.mailDate(headerValue(m.Payload.Headers, "Date")),
			Snippet: text.Cut(html.UnescapeString(m.Snippet), 140),
			Unread:  slices.Contains(m.LabelIDs, "UNREAD"),
		}, nil
	})
	if err != nil {
		return mailSearchOutput{}, err
	}
	total := max(listed.ResultSizeEstimate, len(items))
	return mcpserver.Fit(items, maxResultBytes, false, func(kept []mailItem, truncated bool) mailSearchOutput {
		return mailSearchOutput{Total: total, Messages: kept, Truncated: truncated}
	}), nil
}
