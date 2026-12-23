package mcpserver

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
)

func coerceValue(raw json.RawMessage, valueType reflect.Type) (json.RawMessage, bool) {
	for valueType.Kind() == reflect.Pointer {
		valueType = valueType.Elem()
	}
	switch valueType.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return coerceInteger(raw, integerKind{bits: valueType.Bits()})
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return coerceInteger(raw, integerKind{bits: valueType.Bits(), unsigned: true})
	case reflect.Struct:
		return coerceObject(raw, structFields(valueType), nil)
	case reflect.Map:
		return coerceObject(raw, nil, valueType.Elem())
	case reflect.Slice, reflect.Array:
		return coerceList(raw, valueType.Elem())
	}
	return raw, false
}

func coerceObject(raw json.RawMessage, fields map[string]reflect.Type, elem reflect.Type) (json.RawMessage, bool) {
	if elem == nil && len(fields) == 0 {
		return raw, false
	}
	var values map[string]json.RawMessage
	if err := json.Unmarshal(bytes.TrimSpace(raw), &values); err != nil || values == nil {
		return raw, false
	}
	changed := false
	for key, value := range values {
		fieldType := elem
		if elem == nil {
			var ok bool
			if fieldType, ok = lookupField(fields, key); !ok {
				continue
			}
		}
		if replacement, ok := coerceValue(value, fieldType); ok {
			values[key] = replacement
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

func coerceList(raw json.RawMessage, elem reflect.Type) (json.RawMessage, bool) {
	var values []json.RawMessage
	if err := json.Unmarshal(bytes.TrimSpace(raw), &values); err != nil || values == nil {
		return raw, false
	}
	changed := false
	for index, value := range values {
		if replacement, ok := coerceValue(value, elem); ok {
			values[index] = replacement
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

func lookupField(fields map[string]reflect.Type, key string) (reflect.Type, bool) {
	if fieldType, ok := fields[key]; ok {
		return fieldType, true
	}
	for name, fieldType := range fields {
		if strings.EqualFold(name, key) {
			return fieldType, true
		}
	}
	return nil, false
}

func structFields(structType reflect.Type) map[string]reflect.Type {
	fields := map[string]reflect.Type{}
	collectFields(structType, fields, map[reflect.Type]bool{})
	return fields
}

func collectFields(structType reflect.Type, fields map[string]reflect.Type, seen map[reflect.Type]bool) {
	if seen[structType] {
		return
	}
	seen[structType] = true
	for index := 0; index < structType.NumField(); index++ {
		field := structType.Field(index)
		tag := field.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, _, _ := strings.Cut(tag, ",")
		fieldType := field.Type
		for fieldType.Kind() == reflect.Pointer {
			fieldType = fieldType.Elem()
		}
		if field.Anonymous && name == "" && fieldType.Kind() == reflect.Struct {
			collectFields(fieldType, fields, seen)
			continue
		}
		if name == "" {
			if !field.IsExported() {
				continue
			}
			name = field.Name
		}
		if _, taken := fields[name]; !taken {
			fields[name] = field.Type
		}
	}
}
