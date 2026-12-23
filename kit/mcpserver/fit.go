package mcpserver

import "encoding/json"

func Fit[T, R any](items []T, maxBytes int, dropFront bool, build func(kept []T, truncated bool) R) R {
	if items == nil {
		items = make([]T, 0)
	}
	candidate := build(items, false)
	if fits(candidate, maxBytes) {
		return candidate
	}
	start, end := 0, len(items)
	for start < end {
		if dropFront {
			start++
		} else {
			end--
		}
		candidate = build(items[start:end], true)
		if fits(candidate, maxBytes) {
			return candidate
		}
	}
	return build(items[:0], len(items) > 0)
}

func fits(value any, maxBytes int) bool {
	encoded, err := json.Marshal(value)
	return err == nil && (maxBytes <= 0 || len(encoded) <= maxBytes)
}

func Limit(value, fallback, maximum int) int {
	if value <= 0 {
		return fallback
	}
	if maximum > 0 && value > maximum {
		return maximum
	}
	return value
}
