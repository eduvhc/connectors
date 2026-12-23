package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func (s *Server) coerceIntegers(next sdk.MethodHandler) sdk.MethodHandler {
	return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
		if method == "tools/call" && sdk.HasParams(req) {
			if params, ok := req.GetParams().(*sdk.CallToolParamsRaw); ok && params != nil {
				s.mu.RLock()
				inputType, exists := s.inputs[params.Name]
				s.mu.RUnlock()
				if exists {
					if normalized, changed := normalizeArguments(params.Arguments, inputType); changed {
						params.Arguments = normalized
					}
				}
			}
		}
		return next(ctx, method, req)
	}
}

func normalizeArguments(raw json.RawMessage, inputType reflect.Type) (json.RawMessage, bool) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return raw, false
	}
	normalized, changed := coerceValue(raw, inputType)
	if !changed {
		return raw, false
	}
	return normalized, true
}
