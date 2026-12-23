package mcp

import (
	"context"
	"io"
	"os"
	"strings"

	"github.com/eduvhc/connectors/kit/text"

	"github.com/eduvhc/connectors/google/client"
	"github.com/eduvhc/connectors/kit/mcpserver"
)

type driveReadInput struct {
	FileID   string `json:"file_id" jsonschema:"file id from drive_search"`
	MaxChars int    `json:"max_chars,omitempty" jsonschema:"characters, default 6000, max 12000"`
}

type driveReadOutput struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	Text      string `json:"text,omitempty"`
	Link      string `json:"link,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
	Note      string `json:"note,omitempty"`
}

func (t *Tools) driveRead(ctx context.Context, input driveReadInput) (driveReadOutput, error) {
	id := strings.TrimSpace(input.FileID)
	if id == "" {
		return driveReadOutput{}, mcpserver.Faultf("file_id is required")
	}
	maxChars := mcpserver.Limit(input.MaxChars, 6000, 12000)
	var meta struct {
		Name        string `json:"name"`
		MimeType    string `json:"mimeType"`
		WebViewLink string `json:"webViewLink"`
		Size        string `json:"size"`
	}
	if err := t.gws.Do(ctx, client.Call{Service: "drive", Resource: "files", Method: "get",
		Params: map[string]any{"fileId": id, "fields": "name,mimeType,webViewLink,size"}}, &meta); err != nil {
		return driveReadOutput{}, err
	}
	output := driveReadOutput{Name: meta.Name, Type: shortType(meta.MimeType), Link: meta.WebViewLink}
	path, cleanup, err := client.TempFile("gmcp-*")
	if err != nil {
		return driveReadOutput{}, err
	}
	defer cleanup()
	call := client.Call{Service: "drive", Resource: "files", Output: path}
	switch {
	case meta.MimeType == docType || meta.MimeType == slidesType:
		call.Method, call.Params = "export", map[string]any{"fileId": id, "mimeType": "text/plain"}
	case meta.MimeType == sheetType:
		call.Method, call.Params = "export", map[string]any{"fileId": id, "mimeType": "text/csv"}
	case strings.HasPrefix(meta.MimeType, "text/") || meta.MimeType == "application/json":
		call.Method, call.Params = "get", map[string]any{"fileId": id, "alt": "media"}
	default:
		output.Note = "this file type has no text to read here; open the link"
		return output, nil
	}
	if err := t.gws.Do(ctx, call, nil); err != nil {
		return driveReadOutput{}, err
	}
	data, err := readHead(path, maxChars*4)
	if err != nil {
		return driveReadOutput{}, err
	}
	content := strings.TrimSpace(strings.TrimPrefix(string(data), "\ufeff"))
	output.Text = text.Cut(content, maxChars)
	output.Truncated = output.Text != content
	return output, nil
}

func readHead(path string, limit int) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, int64(limit)))
}
