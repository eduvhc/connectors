package client

import (
	"encoding/json"
	"net/http"
	"strings"
)

func clampLimit(limit, fallback int) int {
	if limit <= 0 {
		return fallback
	}
	return min(limit, maxListLimit)
}

func decodeResponse(body []byte, target any, name string) error {
	if err := json.Unmarshal(body, target); err != nil {
		return &APIError{Status: http.StatusOK, Body: "unreadable " + name + " response"}
	}
	return nil
}

func firstString(values map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, _ := values[key].(string); value != "" {
			return value
		}
	}
	return ""
}

func resolveNextLink(link, base string) string {
	if link == "" {
		return ""
	}
	if strings.HasPrefix(link, "http://") || strings.HasPrefix(link, "https://") {
		return link
	}
	return strings.TrimRight(base, "/") + "/" + strings.TrimLeft(link, "/")
}
