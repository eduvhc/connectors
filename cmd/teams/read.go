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

const (
	jsonFlag      = "json"
	countFlag     = "n"
	readFailedFmt = "Teams read failed: %v"
)

func newFlags(name string) (*flag.FlagSet, *bool) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return fs, fs.Bool(jsonFlag, false, "print JSON")
}

func writeJSON(value any) {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		fmt.Fprintf(stderr, readFailedFmt+"\n", err)
		return
	}
	fmt.Fprintln(stdout, string(encoded))
}

func readError(err error) int {
	fmt.Fprintf(stderr, readFailedFmt+"\n", err)
	return 1
}

func chatsCommand(ctx context.Context, args []string) int {
	fs, asJSON := newFlags("chats")
	limit := fs.Int(countFlag, teams.DefaultChatLimit, "number of chats")
	if fs.Parse(args) != nil {
		return 2
	}
	chats, err := teams.NewClient(teams.DefaultConfig()).Chats(ctx, *limit)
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
			if when := shortTime(chat.LastMessage.Time); when != "" {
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

func channelsCommand(ctx context.Context, args []string) int {
	fs, asJSON := newFlags("channels")
	if fs.Parse(reorderFlags(args, nil)) != nil {
		return 2
	}
	filter := strings.ToLower(strings.Join(fs.Args(), " "))
	channels, err := teams.NewClient(teams.DefaultConfig()).Channels(ctx)
	if err != nil {
		return readError(err)
	}
	var filtered []teams.Channel
	for _, channel := range channels {
		if filter == "" || strings.Contains(strings.ToLower(channel.TeamName+" "+channel.DisplayName), filter) {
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

func messagesCommand(ctx context.Context, args []string) int {
	fs, asJSON := newFlags("messages")
	limit := fs.Int(countFlag, teams.DefaultMessageLimit, "number of messages")
	threadRoot := fs.String("thread", "", "show replies under a root message id")
	if fs.Parse(reorderFlags(args, map[string]bool{countFlag: true, "thread": true})) != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(stderr, "usage: teams messages <conversation> [-n N] [--thread ROOT] [--json]")
		return 2
	}
	conversation := resolveConversationArgument(fs.Arg(0))
	messages, err := teams.NewClient(teams.DefaultConfig()).Messages(ctx, conversation, teams.MessageOptions{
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
		header := sender
		if when := shortTime(message.Time); when != "" {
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

func calendarCommand(ctx context.Context, args []string) int {
	fs, asJSON := newFlags("calendar")
	fromFlag := fs.String("from", "today", "start: now, today, tomorrow, YYYY-MM-DD, or a time")
	days := fs.Int("days", teams.DefaultCalendarDays, "number of days")
	limit := fs.Int("limit", teams.DefaultCalendarLimit, "maximum events")
	zoneFlag := fs.String("timezone", "", "IANA time zone")
	if fs.Parse(args) != nil {
		return 2
	}
	if *days <= 0 {
		fmt.Fprintf(stderr, readFailedFmt+"\n", "--days must be positive")
		return 2
	}
	cfg := teams.DefaultConfig()
	if *zoneFlag != "" {
		cfg.TimeZone = *zoneFlag
	}
	location, err := time.LoadLocation(cfg.TimeZone)
	if err != nil {
		fmt.Fprintf(stderr, readFailedFmt+"\n", "unknown time zone: "+cfg.TimeZone)
		return 2
	}
	now := time.Now().In(location)
	from, err := parseWhen(*fromFlag, location, now)
	if err != nil {
		fmt.Fprintf(stderr, readFailedFmt+"\n", err)
		return 2
	}
	until := from.AddDate(0, 0, *days)
	if *fromFlag == "now" {
		until = now.Add(time.Duration(*days) * 24 * time.Hour)
	}
	events, err := teams.NewClient(cfg).Calendar(ctx, teams.CalendarOptions{From: from, Until: until, Limit: *limit})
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
		timeText := shortGraphTime(event.Start.DateTime)
		if event.IsAllDay {
			timeText += " all day"
		} else if end := event.End.DateTime; end != "" {
			if len(timeText) >= 10 && len(end) >= 10 && timeText[:10] == end[:10] {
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

func presenceCommand(ctx context.Context, args []string) int {
	if len(args) > 0 {
		if args[0] != "status" {
			fmt.Fprintln(stderr, "usage: teams presence status [--json]")
			return 2
		}
		args = args[1:]
	}
	fs, asJSON := newFlags("presence status")
	if fs.Parse(args) != nil {
		return 2
	}
	status, err := teams.NewClient(teams.DefaultConfig()).Presence(ctx)
	if err != nil {
		return readError(err)
	}
	if *asJSON {
		writeJSON(status)
		return 0
	}
	fmt.Fprintf(stdout, "Teams shows %s (%s)", status.Availability, status.Activity)
	if status.Forced != nil && status.Forced.Availability != "" {
		fmt.Fprintf(stdout, ", preferred %s", status.Forced.Availability)
	}
	if status.OutOfOffice {
		fmt.Fprint(stdout, ", out of office")
	}
	fmt.Fprintln(stdout)
	return 0
}

func authCommand(ctx context.Context, args []string) int {
	if len(args) > 0 {
		if args[0] != "status" {
			fmt.Fprintln(stderr, "usage: teams auth status [--json]")
			return 2
		}
		args = args[1:]
	}
	fs, asJSON := newFlags("auth status")
	if fs.Parse(args) != nil {
		return 2
	}
	status := teams.NewClient(teams.DefaultConfig()).AuthStatus(ctx)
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
		if decoded, err := url.PathUnescape(segment); err == nil && strings.HasPrefix(decoded, "19:") {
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

func oneLine(value string, max int) string {
	text := strings.Join(strings.Fields(value), " ")
	runes := []rune(text)
	if len(runes) > max {
		return string(runes[:max-1]) + "…"
	}
	return text
}
