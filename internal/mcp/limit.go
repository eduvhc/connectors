package mcp

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

const (
	maxResultBytes    = 16 << 10
	maxMessageText    = 4000
	maxPreviewLetters = 120
	maxPeople         = 10
)

func fitsResult(value any) bool {
	encoded, err := json.Marshal(value)
	return err == nil && len(encoded) <= maxResultBytes
}

func combineHints(hints ...string) string {
	seen := map[string]bool{}
	var parts []string
	for _, hint := range hints {
		hint = strings.TrimSpace(hint)
		if hint == "" || seen[hint] {
			continue
		}
		seen[hint] = true
		parts = append(parts, hint)
	}
	return strings.Join(parts, "; ")
}

func fitResult[T any, R any](items []T, build func([]T, bool, string) R, baseTruncated bool, baseHint, cutHint string, dropFront bool) R {
	if items == nil {
		items = make([]T, 0)
	}
	hint := func(cut bool) string {
		if cut {
			return combineHints(baseHint, cutHint)
		}
		return baseHint
	}
	candidate := build(items, baseTruncated, hint(false))
	if fitsResult(candidate) {
		return candidate
	}
	start, end := 0, len(items)
	for start < end {
		if dropFront {
			start++
		} else {
			end--
		}
		truncated := true
		if len(items[start:end]) == 0 && !baseTruncated {
			truncated = len(items) > 0
		}
		candidate = build(items[start:end], truncated, hint(true))
		if fitsResult(candidate) {
			return candidate
		}
	}
	truncated := baseTruncated
	if len(items) > 0 {
		truncated = true
	}
	return build(items[:0], truncated, hint(len(items) > 0))
}

func clipText(text string, maxBytes int) (string, bool) {
	if len(text) <= maxBytes {
		return text, false
	}
	const ellipsis = "…"
	limit := maxBytes - len(ellipsis)
	if limit < 0 {
		limit = 0
	}
	var builder strings.Builder
	for _, value := range text {
		if builder.Len()+utf8.RuneLen(value) > limit {
			break
		}
		builder.WriteRune(value)
	}
	builder.WriteString(ellipsis)
	return builder.String(), true
}

func boundedLimit(value, fallback, maximum int) int {
	if value <= 0 {
		return fallback
	}
	if maximum > 0 && value > maximum {
		return maximum
	}
	return value
}
