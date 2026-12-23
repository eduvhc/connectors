package mcp

import (
	"strings"

	"github.com/eduvhc/connectors/kit/mcpserver"
)

const (
	maxResultBytes    = 16 << 10
	maxMessageText    = 4000
	maxPreviewLetters = 120
	maxPeople         = 10
)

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
	return mcpserver.Fit(items, maxResultBytes, dropFront, func(kept []T, cut bool) R {
		hint := baseHint
		if cut {
			hint = combineHints(baseHint, cutHint)
		}
		return build(kept, baseTruncated || cut, hint)
	})
}
