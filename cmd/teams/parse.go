package main

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

const teamsConversationPrefix = "19:"

func resolveConversationArgument(arg string) string {
	parsed, err := url.Parse(arg)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https" && parsed.Scheme != "msteams") {
		return arg
	}
	for _, segment := range strings.Split(parsed.Path, "/") {
		if decoded, err := url.PathUnescape(segment); err == nil && strings.HasPrefix(decoded, teamsConversationPrefix) {
			return decoded
		}
	}
	return arg
}

func parseWhen(value string, location *time.Location, now time.Time) (time.Time, error) {
	switch strings.ToLower(value) {
	case "", "today":
		return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location), nil
	case "now":
		return now, nil
	case "tomorrow":
		next := now.AddDate(0, 0, 1)
		return time.Date(next.Year(), next.Month(), next.Day(), 0, 0, 0, 0, location), nil
	}
	for _, layout := range []string{"2006-01-02", "2006-01-02 15:04", "2006-01-02T15:04", "2006-01-02 15:04:05"} {
		if parsed, err := time.ParseInLocation(layout, value, location); err == nil {
			return parsed, nil
		}
	}
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed, nil
	}
	return time.Time{}, fmt.Errorf("cannot parse time %q", value)
}

func reorderFlags(args []string, valueFlags map[string]bool) []string {
	var flags, positionals []string
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			positionals = append(positionals, arg)
			continue
		}
		flags = append(flags, arg)
		name := strings.TrimLeft(arg, "-")
		if strings.Contains(name, "=") {
			continue
		}
		if valueFlags[name] && index+1 < len(args) {
			index++
			flags = append(flags, args[index])
		}
	}
	return append(flags, positionals...)
}
