package keepalive

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	minWindowMinutes = 60
	maxSlackMinutes  = 60
	maxThroughDays   = 90
	minutesPerDay    = 24 * 60
	clearThrough     = "none"
)

var dayNames = map[string]int{
	"mon": 1, "monday": 1, "tue": 2, "tuesday": 2, "wed": 3, "wednesday": 3, "thu": 4, "thursday": 4,
	"fri": 5, "friday": 5, "sat": 6, "saturday": 6, "sun": 7, "sunday": 7,
}

type Request struct {
	From         string `json:"from,omitempty" jsonschema:"start of the working day as HH:MM, for example 08:30"`
	Until        string `json:"until,omitempty" jsonschema:"end of the working day as HH:MM, at least 60 minutes after from"`
	SlackMinutes *int   `json:"slack_minutes,omitempty" jsonschema:"random minutes added before the start and after the end each day, 0 to 60; 0 means none"`
	Days         string `json:"days,omitempty" jsonschema:"working days, such as mon-fri, mon wed fri or 1-5"`
	Through      string `json:"through,omitempty" jsonschema:"last date these hours apply, YYYY-MM-DD, at most 90 days ahead; after it the defaults return. Omitted keeps the date already set; none makes the hours permanent"`
}

type Info struct {
	Days         []int  `json:"days"`
	From         string `json:"from"`
	Until        string `json:"until"`
	SlackMinutes int    `json:"slackMinutes"`
}

type override struct {
	Info
	Through string `json:"through,omitempty"`
	SetAt   string `json:"setAt"`
}

func (s Schedule) Current(time.Time) Schedule { return s }

func (s Schedule) Info() Info {
	days := make([]int, 0, len(s.Days))
	for day, on := range s.Days {
		if on {
			days = append(days, day)
		}
	}
	sort.Ints(days)
	return Info{Days: days, From: clock(s.From), Until: clock(s.Until), SlackMinutes: s.Slack}
}

func (s Schedule) Validate() error {
	switch {
	case len(s.Days) == 0:
		return fmt.Errorf("at least one working day is needed")
	case s.Until-s.From < minWindowMinutes:
		return fmt.Errorf("the working day must last at least %d minutes", minWindowMinutes)
	case s.Slack < 0 || s.Slack > maxSlackMinutes:
		return fmt.Errorf("slack_minutes must be between 0 and %d", maxSlackMinutes)
	case s.From-s.Slack < 0 || s.Until+s.Slack > minutesPerDay:
		return fmt.Errorf("from and until with the slack must stay within one day")
	}
	return nil
}

func apply(current Schedule, storedThrough string, request Request, now time.Time) (Schedule, string, error) {
	next := Schedule{Days: current.Days, From: current.From, Until: current.Until, Slack: current.Slack}
	var err error
	if request.From != "" {
		if next.From, err = parseClock(request.From); err != nil {
			return Schedule{}, "", fmt.Errorf("from: %w", err)
		}
	}
	if request.Until != "" {
		if next.Until, err = parseClock(request.Until); err != nil {
			return Schedule{}, "", fmt.Errorf("until: %w", err)
		}
	}
	if request.SlackMinutes != nil {
		next.Slack = *request.SlackMinutes
	}
	if strings.TrimSpace(request.Days) != "" {
		if next.Days, err = ParseDays(request.Days); err != nil {
			return Schedule{}, "", err
		}
	}
	through, err := resolveThrough(request, storedThrough, now)
	if err != nil {
		return Schedule{}, "", err
	}
	return next, through, next.Validate()
}

func ParseDays(value string) (map[int]bool, error) {
	days := map[int]bool{}
	for _, token := range strings.FieldsFunc(strings.ToLower(value), func(r rune) bool { return r == ',' || r == ' ' }) {
		first, last, isRange := strings.Cut(token, "-")
		start, err := dayNumber(first)
		if err != nil {
			return nil, err
		}
		end := start
		if isRange {
			if end, err = dayNumber(last); err != nil {
				return nil, err
			}
		}
		for day := start; ; day = day%7 + 1 {
			days[day] = true
			if day == end {
				break
			}
		}
	}
	if len(days) == 0 {
		return nil, fmt.Errorf("days: name at least one day, such as mon-fri")
	}
	return days, nil
}

func dayNumber(token string) (int, error) {
	if number, ok := dayNames[token]; ok {
		return number, nil
	}
	if number, err := strconv.Atoi(token); err == nil && number >= 1 && number <= 7 {
		return number, nil
	}
	return 0, fmt.Errorf("days: %q is not a day; use mon to sun, ranges such as mon-fri, or 1 to 7", token)
}

func resolveThrough(request Request, stored string, now time.Time) (string, error) {
	switch value := strings.ToLower(strings.TrimSpace(request.Through)); value {
	case "":
		return stored, nil
	case clearThrough:
		return "", nil
	}
	return parseThrough(request.Through, now)
}

func parseThrough(value string, now time.Time) (string, error) {
	day, err := time.ParseInLocation(dateLayout, strings.TrimSpace(value), now.Location())
	if err != nil {
		return "", fmt.Errorf("through must be a date as YYYY-MM-DD")
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if day.Before(today) || day.After(today.AddDate(0, 0, maxThroughDays)) {
		return "", fmt.Errorf("through must be from today to %d days ahead", maxThroughDays)
	}
	return day.Format(dateLayout), nil
}

func (i Info) Schedule() (Schedule, error) {
	from, err := parseClock(i.From)
	if err != nil {
		return Schedule{}, err
	}
	until, err := parseClock(i.Until)
	if err != nil {
		return Schedule{}, err
	}
	days := map[int]bool{}
	for _, day := range i.Days {
		days[day] = true
	}
	schedule := Schedule{Days: days, From: from, Until: until, Slack: i.SlackMinutes}
	return schedule, schedule.Validate()
}

func (o override) expired(now time.Time) bool {
	return o.Through != "" && now.Format(dateLayout) > o.Through
}

func newOverride(schedule Schedule, through string, now time.Time) override {
	return override{Info: schedule.Info(), Through: through, SetAt: now.Format(time.RFC3339)}
}
