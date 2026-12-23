package mcp

import (
	"context"
	"strings"

	"github.com/eduvhc/connectors/google/client"
	"github.com/eduvhc/connectors/kit/mcpserver"
)

type docWriteInput struct {
	DocID string `json:"doc_id,omitempty" jsonschema:"append to this Doc; omit to create one"`
	Title string `json:"title,omitempty" jsonschema:"title of a new Doc"`
	Text  string `json:"text" jsonschema:"plain text to add at the end"`
}

type docWriteOutput struct {
	DocID string `json:"doc_id"`
	Link  string `json:"link"`
}

func (t *Tools) docWrite(ctx context.Context, input docWriteInput) (docWriteOutput, error) {
	if strings.TrimSpace(input.Text) == "" {
		return docWriteOutput{}, mcpserver.Faultf("text is required")
	}
	id := strings.TrimSpace(input.DocID)
	if id == "" {
		title := firstNonEmpty(input.Title, "Untitled")
		var created struct {
			DocumentID string `json:"documentId"`
		}
		if err := t.gws.Do(ctx, client.Call{Service: "docs", Resource: "documents", Method: "create",
			Params: map[string]any{"fields": "documentId"}, Body: map[string]any{"title": title}}, &created); err != nil {
			return docWriteOutput{}, err
		}
		id = created.DocumentID
	}
	text := input.Text
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	err := t.gws.Do(ctx, client.Call{Service: "docs", Resource: "documents", Method: "batchUpdate",
		Params: map[string]any{"documentId": id},
		Body:   map[string]any{"requests": []any{map[string]any{"insertText": map[string]any{"endOfSegmentLocation": map[string]any{}, "text": text}}}}}, nil)
	return docWriteOutput{DocID: id, Link: "https://docs.google.com/document/d/" + id + "/edit"}, err
}
