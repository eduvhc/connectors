package mcp

import (
	"context"
	"strings"

	"github.com/eduvhc/connectors/kit/mcpserver"

	"github.com/eduvhc/connectors/google/client"
	"github.com/eduvhc/connectors/kit/text"
)

type driveSearchInput struct {
	Query string `json:"query" jsonschema:"words in the name or text, or a Drive q expression"`
	Limit int    `json:"limit,omitempty" jsonschema:"files, 1 to 25, default 10"`
}

type fileItem struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Modified string `json:"modified"`
	Link     string `json:"link,omitempty"`
}

type driveSearchOutput struct {
	Files     []fileItem `json:"files"`
	Truncated bool       `json:"truncated,omitempty"`
}

func driveQuery(query string) string {
	query = strings.TrimSpace(query)
	for _, operator := range []string{" contains ", " = ", " != ", " in parents", "modifiedTime", "mimeType"} {
		if strings.Contains(query, operator) {
			if !strings.Contains(query, "trashed") {
				query += " and trashed = false"
			}
			return query
		}
	}
	escaped := strings.ReplaceAll(strings.ReplaceAll(query, `\`, `\\`), "'", `\'`)
	return "(name contains '" + escaped + "' or fullText contains '" + escaped + "') and trashed = false"
}

func (t *Tools) driveSearch(ctx context.Context, input driveSearchInput) (driveSearchOutput, error) {
	if strings.TrimSpace(input.Query) == "" {
		return driveSearchOutput{}, mcpserver.Faultf("query is required")
	}
	var listed struct {
		Files []struct {
			ID           string `json:"id"`
			Name         string `json:"name"`
			MimeType     string `json:"mimeType"`
			ModifiedTime string `json:"modifiedTime"`
			WebViewLink  string `json:"webViewLink"`
		} `json:"files"`
	}
	params := map[string]any{"q": driveQuery(input.Query), "pageSize": mcpserver.Limit(input.Limit, 10, 25),
		"fields": "files(id,name,mimeType,modifiedTime,webViewLink)"}
	if !strings.Contains(params["q"].(string), "fullText") {
		params["orderBy"] = "modifiedTime desc"
	}
	if err := t.gws.Do(ctx, client.Call{Service: "drive", Resource: "files", Method: "list", Params: params}, &listed); err != nil {
		return driveSearchOutput{}, err
	}
	items := make([]fileItem, 0, len(listed.Files))
	for _, f := range listed.Files {
		items = append(items, fileItem{ID: f.ID, Name: text.Cut(f.Name, 120), Type: shortType(f.MimeType), Modified: t.local(f.ModifiedTime), Link: f.WebViewLink})
	}
	return mcpserver.Fit(items, maxResultBytes, false, func(kept []fileItem, truncated bool) driveSearchOutput {
		return driveSearchOutput{Files: kept, Truncated: truncated}
	}), nil
}
