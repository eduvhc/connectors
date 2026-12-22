package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/url"
	"strings"
	"time"

	teams "github.com/eduvhc/teams-stuff"
)

func readConfig() teams.Config {
	return teams.DefaultConfig()
}

func writeJSON(value any) {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		fmt.Fprintln(stderr, "Teams read failed:", err)
		return
	}
	fmt.Fprintln(stdout, string(encoded))
}

func readError(err error) int {
	fmt.Fprintln(stderr, "Teams read failed:", err)
	return 1
}

func chatsCommand(args []string) int {
	fs := flag.NewFlagSet("chats", flag.ContinueOnError)
	fs.SetOutput(stderr)
	limit := fs.Int("n", 50, "number of chats")
	asJSON := fs.Bool("json", false, "print JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	client := teams.NewClient(readConfig())
	chats, err := client.Chats(context.Background(), *limit)
	if err != nil {
		return readError(err)
	}
	if *asJSON {
		writeJSON(chats)
		return 0
	}
	if len(chats) == 0 {
		fmt.Fprintln(stdout, "No chats found.")
		return 0
	}
	for _, chat := range chats {
		name := chat.Topic
		if name == "" && len(chat.Members) > 0 {
			name = strings.Join(chat.Members, ", ")
		}
		if name == "" {
			name = chat.ID
		}
		line := name
		if chat.LastMessage != nil {
			preview := oneLine(chat.LastMessage.Text, 80)
			when := shortTime(chat.LastMessage.Time)
			if when != "" {
				line = when + "  " + line
			}
			if preview != "" {
				line += "  | " + preview
			}
		}
		fmt.Fprintln(stdout, line)
		fmt.Fprintln(stdout, "  "+chat.ID)
	}
	return 0
}

func channelsCommand(args []string) int {
	fs := flag.NewFlagSet("channels", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print JSON")
	if err := fs.Parse(reorderFlags(args, nil)); err != nil {
		return 2
	}
	filter := strings.ToLower(strings.Join(fs.Args(), " "))
	client := teams.NewClient(readConfig())
	channels, err := client.Channels(context.Background())
	if err != nil {
		return readError(err)
	}
	filtered := []teams.Channel{}
	for _, channel := range channels {
		haystack := strings.ToLower(channel.TeamName + " " + channel.DisplayName)
		if filter == "" || strings.Contains(haystack, filter) {
			filtered = append(filtered, channel)
		}
	}
	if *asJSON {
		writeJSON(filtered)
		return 0
	}
	if len(filtered) == 0 {
		fmt.Fprintln(stdout, "No channels found.")
		return 0
	}
	lastTeam := ""
	for _, channel := range filtered {
		if channel.TeamName != lastTeam {
			fmt.Fprintln(stdout, channel.TeamName)
			lastTeam = channel.TeamName
		}
		kind := channel.MembershipType
		if kind == "" {
			kind = "standard"
		}
		fmt.Fprintf(stdout, "  %s [%s]\n    %s\n", channel.DisplayName, kind, channel.ID)
	}
	return 0
}

func messagesCommand(args []string) int {
	fs := flag.NewFlagSet("messages", flag.ContinueOnError)
	fs.SetOutput(stderr)
	limit := fs.Int("n", 30, "number of messages")
	threadRoot := fs.String("thread", "", "show replies under a root message id")
	asJSON := fs.Bool("json", false, "print JSON")
	if err := fs.Parse(reorderFlags(args, map[string]bool{"n": true, "thread": true})); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(stderr, "usage: teams messages <conversation> [-n N] [--thread ROOT] [--json]")
		return 2
	}
	conversation := resolveConversationArgument(fs.Arg(0))
	client := teams.NewClient(readConfig())
	messages, err := client.Messages(context.Background(), conversation, teams.MessageOptions{
		Limit:      *limit,
		ThreadRoot: *threadRoot,
	})
	if err != nil {
		return readError(err)
	}
	if *asJSON {
		writeJSON(messages)
		return 0
	}
	if len(messages) == 0 {
		fmt.Fprintln(stdout, "No messages found.")
		return 0
	}
	for _, message := range messages {
		sender := message.SenderName
		if sender == "" {
			sender = message.Sender
		}
		if sender == "" {
			sender = "unknown"
		}
		when := shortTime(message.Time)
		header := sender
		if when != "" {
			header = when + "  " + header
		}
		if message.ID != "" {
			header += "  [" + message.ID + "]"
		}
		fmt.Fprintln(stdout, header)
		for _, line := range strings.Split(message.Text, "\n") {
			if strings.TrimSpace(line) != "" {
				fmt.Fprintln(stdout, "  "+line)
			}
		}
	}
	return 0
}

func calendarCommand(args []string) int {
	fs := flag.NewFlagSet("calendar", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fromFlag := fs.String("from", "today", "start: now, today, tomorrow, YYYY-MM-DD, or a time")
	days := fs.Int("days", 7, "number of days")
	limit := fs.Int("limit", 100, "maximum events")
	zoneFlag := fs.String("timezone", "", "IANA time zone")
	asJSON := fs.Bool("json", false, "print JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *days <= 0 {
		fmt.Fprintln(stderr, "Teams read failed: --days must be positive")
		return 2
	}
	cfg := readConfig()
	if *zoneFlag != "" {
		cfg.TimeZone = *zoneFlag
	}
	location, err := time.LoadLocation(cfg.TimeZone)
	if err != nil {
		fmt.Fprintln(stderr, "Teams read failed: unknown time zone:", cfg.TimeZone)
		return 2
	}
	now := time.Now().In(location)
	from, err := parseWhen(*fromFlag, location, now)
	if err != nil {
		fmt.Fprintln(stderr, "Teams read failed:", err)
		return 2
	}
	until := from.AddDate(0, 0, *days)
	if *fromFlag == "now" {
		until = now.Add(time.Duration(*days) * 24 * time.Hour)
	}
	client := teams.NewClient(cfg)
	events, err := client.Calendar(context.Background(), teams.CalendarOptions{
		From:  from,
		Until: until,
		Limit: *limit,
	})
	if err != nil {
		return readError(err)
	}
	if *asJSON {
		writeJSON(events)
		return 0
	}
	if len(events) == 0 {
		fmt.Fprintln(stdout, "No calendar events found.")
		return 0
	}
	for _, event := range events {
		header := event.Subject
		if header == "" {
			header = "(no subject)"
		}
		startText := shortGraphTime(event.Start.DateTime)
		timeText := startText
		if event.IsAllDay {
			timeText += " all day"
		} else if end := event.End.DateTime; end != "" {
			if len(startText) >= 10 && len(end) >= 10 && startText[:10] == end[:10] {
				timeText += "-" + clockPart(end)
			} else {
				timeText += "-" + shortGraphTime(end)
			}
		}
		fmt.Fprintf(stdout, "%s  %s", timeText, header)
		if event.Location != "" {
			fmt.Fprintf(stdout, " @ %s", event.Location)
		}
		if event.Organizer.Name != "" {
			fmt.Fprintf(stdout, " (%s)", event.Organizer.Name)
		}
		fmt.Fprintln(stdout)
		if event.Online && event.JoinURL != "" {
			fmt.Fprintln(stdout, "  join: "+event.JoinURL)
		}
		fmt.Fprintln(stdout, "  id: "+event.ID)
	}
	return 0
}

func authCommand(args []string) int {
	if len(args) > 0 && args[0] != "status" {
		fmt.Fprintln(stderr, "usage: teams auth status [--json]")
		return 2
	}
	rest := args
	if len(rest) > 0 {
		rest = rest[1:]
	}
	fs := flag.NewFlagSet("auth", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print JSON")
	if err := fs.Parse(rest); err != nil {
		return 2
	}
	client := teams.NewClient(readConfig())
	status := client.AuthStatus(context.Background())
	if *asJSON {
		writeJSON(status)
	} else {
		if status.SignedIn {
			if status.User != "" {
				fmt.Fprintln(stdout, "Signed in as "+status.User)
			} else {
				fmt.Fprintln(stdout, "Signed in")
			}
		} else {
			fmt.Fprintln(stdout, "Not signed in")
		}
		for _, audience := range status.Audiences {
			if audience.OK {
				fmt.Fprintf(stdout, "%s ok\n", audience.Resource)
			} else {
				fmt.Fprintf(stdout, "%s failed: %s\n", audience.Resource, audience.Error)
			}
		}
		if status.AuthzOK {
			fmt.Fprintf(stdout, "authz ok (region %s, chat %s)\n", status.Region, status.ChatService)
		} else if status.AuthzError != "" {
			fmt.Fprintln(stdout, "authz failed:", status.AuthzError)
		}
		if status.RenewsAutomatically {
			fmt.Fprintln(stdout, "sign-in renews automatically on use; no background calls")
		} else if status.NeedsLogin {
			fmt.Fprintln(stdout, "sign-in needs 'teams login'")
		}
	}
	if !status.SignedIn || !status.AuthzOK {
		return 1
	}
	for _, audience := range status.Audiences {
		if !audience.OK {
			return 1
		}
	}
	return 0
}

func resolveConversationArgument(arg string) string {
	parsed, err := url.Parse(arg)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https" && parsed.Scheme != "msteams") {
		return arg
	}
	for _, segment := range strings.Split(parsed.Path, "/") {
		decoded, err := url.PathUnescape(segment)
		if err == nil && strings.HasPrefix(decoded, "19:") {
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

func reorderFlags(args []string, valueFlags map[string]bool) []string {
	flags := []string{}
	positionals := []string{}
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if strings.HasPrefix(arg, "-") && arg != "-" {
			flags = append(flags, arg)
			name := strings.TrimLeft(arg, "-")
			if strings.Contains(name, "=") {
				continue
			}
			if valueFlags[name] && index+1 < len(args) {
				index++
				flags = append(flags, args[index])
			}
			continue
		}
		positionals = append(positionals, arg)
	}
	return append(flags, positionals...)
}

func oneLine(value string, max int) string {
	text := strings.Join(strings.Fields(value), " ")
	runes := []rune(text)
	if len(runes) > max {
		return string(runes[:max-1]) + "…"
	}
	return text
}
