package mcpserver

import (
	"encoding/json"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func wireSize(structured []byte) int {
	result := &sdk.CallToolResult{
		Content:           []sdk.Content{&sdk.TextContent{Text: string(structured)}},
		StructuredContent: json.RawMessage(structured),
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		return len(structured) * 2
	}
	return len(encoded)
}
