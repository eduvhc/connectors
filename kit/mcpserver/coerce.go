package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"reflect"
	"strconv"
	"strings"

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
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return raw, false
	}
	fields := integerFields(inputType, map[reflect.Type]bool{})
	if len(fields) == 0 {
		return raw, false
	}
	var values map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &values); err != nil || values == nil {
		return raw, false
	}
	changed := false
	for name, field := range fields {
		value, exists := values[name]
		if !exists {
			continue
		}
		replacement, ok := coerceInteger(value, field)
		if !ok {
			continue
		}
		if !bytes.Equal(bytes.TrimSpace(value), replacement) {
			values[name] = replacement
			changed = true
		}
	}
	if !changed {
		return raw, false
	}
	encoded, err := json.Marshal(values)
	if err != nil {
		return raw, false
	}
	return encoded, true
}

type integerField struct {
	bits     int
	unsigned bool
}

func integerFields(inputType reflect.Type, seen map[reflect.Type]bool) map[string]integerField {
	for inputType.Kind() == reflect.Pointer {
		inputType = inputType.Elem()
	}
	if inputType.Kind() != reflect.Struct || seen[inputType] {
		return nil
	}
	seen[inputType] = true
	fields := map[string]integerField{}
	for index := 0; index < inputType.NumField(); index++ {
		field := inputType.Field(index)
		tag := field.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, _, _ := strings.Cut(tag, ",")
		fieldType := field.Type
		for fieldType.Kind() == reflect.Pointer {
			fieldType = fieldType.Elem()
		}
		if field.Anonymous && name == "" {
			for nestedName, nestedField := range integerFields(fieldType, seen) {
				fields[nestedName] = nestedField
			}
			continue
		}
		if name == "" {
			if !field.IsExported() {
				continue
			}
			name = field.Name
		}
		switch fieldType.Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			fields[name] = integerField{bits: fieldType.Bits()}
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			fields[name] = integerField{bits: fieldType.Bits(), unsigned: true}
		}
	}
	return fields
}

func coerceInteger(raw json.RawMessage, field integerField) (json.RawMessage, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return raw, false
	}
	text := string(trimmed)
	if trimmed[0] == '"' {
		var decoded string
		if err := json.Unmarshal(trimmed, &decoded); err != nil {
			return raw, false
		}
		text = strings.TrimSpace(decoded)
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return raw, false
	}
	rounded := math.Round(value)
	if field.unsigned {
		if rounded < 0 {
			return raw, false
		}
		if field.bits < 64 {
			maximum := math.Exp2(float64(field.bits)) - 1
			if rounded > maximum {
				return raw, false
			}
			return json.RawMessage(strconv.FormatUint(uint64(rounded), 10)), true
		}
		if rounded > math.MaxUint64 {
			return raw, false
		}
		return json.RawMessage(strconv.FormatUint(uint64(rounded), 10)), true
	}
	minimum := -math.Exp2(float64(field.bits - 1))
	maximum := math.Exp2(float64(field.bits-1)) - 1
	if rounded < minimum || rounded > maximum {
		return raw, false
	}
	return json.RawMessage(strconv.FormatInt(int64(rounded), 10)), true
}
