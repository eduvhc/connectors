package main

import (
	"strings"
	"time"
)

func shortTime(value string) string {
	if value == "" {
		return ""
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return value
	}
	return parsed.Local().Format("2006-01-02 15:04")
}

func clockPart(value string) string {
	if len(value) >= 16 {
		return value[11:16]
	}
	return value
}

func shortGraphTime(value string) string {
	if len(value) >= 16 && strings.Contains(value, "T") {
		return value[:10] + " " + value[11:16]
	}
	return value
}

func oneLine(value string, max int) string {
	text := strings.Join(strings.Fields(value), " ")
	runes := []rune(text)
	if len(runes) > max {
		return string(runes[:max-1]) + "…"
	}
	return text
}
