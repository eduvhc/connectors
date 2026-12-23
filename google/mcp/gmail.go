package mcp

import (
	"encoding/base64"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/eduvhc/connectors/kit/text"
)

type header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type messagePart struct {
	MimeType string        `json:"mimeType"`
	Headers  []header      `json:"headers"`
	Body     partBody      `json:"body"`
	Parts    []messagePart `json:"parts"`
}

type partBody struct {
	Data string `json:"data"`
}

type message struct {
	ID       string      `json:"id"`
	ThreadID string      `json:"threadId"`
	LabelIDs []string    `json:"labelIds"`
	Snippet  string      `json:"snippet"`
	Internal string      `json:"internalDate"`
	Payload  messagePart `json:"payload"`
}

func headerValue(headers []header, name string) string {
	for _, h := range headers {
		if strings.EqualFold(h.Name, name) {
			return h.Value
		}
	}
	return ""
}

var addressName = regexp.MustCompile(`^\s*"?([^"<]+?)"?\s*<[^>]+>\s*$`)

func shortAddress(value string) string {
	if match := addressName.FindStringSubmatch(value); match != nil {
		return strings.TrimSpace(match[1])
	}
	return strings.TrimSpace(value)
}

func (t *Tools) mailDate(value string) string {
	if parsed, err := mailParseDate(value); err == nil {
		return parsed.In(t.location).Format("2006-01-02 15:04")
	}
	return value
}

func mailParseDate(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if index := strings.Index(value, " ("); index > 0 {
		value = value[:index]
	}
	for _, layout := range []string{time.RFC1123Z, "Mon, 2 Jan 2006 15:04:05 -0700", "2 Jan 2006 15:04:05 -0700", time.RFC1123} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("unknown date %q", value)
}

func decodeBody(data string) string {
	decoded, err := base64.URLEncoding.DecodeString(data)
	if err != nil {
		decoded, err = base64.RawURLEncoding.DecodeString(data)
		if err != nil {
			return ""
		}
	}
	return string(decoded)
}

func bodyText(part messagePart) string {
	if plain := findPart(part, "text/plain"); plain != "" {
		return plain
	}
	return text.FromHTML(findPart(part, "text/html"))
}

func findPart(part messagePart, mimeType string) string {
	if strings.EqualFold(part.MimeType, mimeType) && part.Body.Data != "" {
		return decodeBody(part.Body.Data)
	}
	for _, child := range part.Parts {
		if text := findPart(child, mimeType); text != "" {
			return text
		}
	}
	return ""
}
