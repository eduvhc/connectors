package client

import (
	"encoding/json"
	"strconv"
	"time"
)

func formatUnix(value float64) string {
	if value > 1e12 {
		value /= 1000
	}
	return time.Unix(int64(value), 0).UTC().Format(time.RFC3339)
}

func parseFlexTime(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var asString string
	if json.Unmarshal(raw, &asString) == nil {
		return parseTimeString(asString)
	}
	var asNumber float64
	if json.Unmarshal(raw, &asNumber) == nil {
		return formatUnix(asNumber)
	}
	return ""
}

func parseTimeString(value string) string {
	if value == "" {
		return ""
	}
	if parsed, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return parsed.UTC().Format(time.RFC3339)
	}
	if numeric, err := strconv.ParseFloat(value, 64); err == nil {
		return formatUnix(numeric)
	}
	return value
}
