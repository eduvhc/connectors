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
)

var dayNames = map[string]int{
	"mon": 1, "monday": 1, "tue": 2, "tuesday": 2, "wed": 3, "wednesday": 3, "thu": 4, "thursday": 4,
	"fri": 5, "friday": 5, "sat": 6, "saturday": 6, "sun": 7, "sunday": 7,
}

type Request struct {
	From         string
	Until        string
	SlackMinutes *int
	Days         string
	Through      string
}

type Override struct {
	Days         []int  `json:"days"`
	From         string `json:"from"`
	Until        string `json:"until"`
	SlackMinutes int    `json:"slackMinutes"`
	Through      string `json:"through,omitempty"`
	SetAt        string `json:"setAt"`
}

type Info struct {
	Days         []int  `json:"days"`
	From         string `json:"from"`
	Until        string `json:"until"`
	SlackMinutes int    `json:"slackMinutes"`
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

func Apply(current Schedule, request Request, now time.Time) (Schedule, string, error) {
	next := Schedule{Days: current.Days, From: current.From, Until: current.Until, Slack: current.Slack}
	var err error
	if request.From != "" {
		if next.From, err = parseClock(strings.ReplaceAll(request.From, ":", "")); err != nil {
			return Schedule{}, "", fmt.Errorf("from: %w", err)
		}
	}
	if request.Until != "" {
		if next.Until, err = parseClock(strings.ReplaceAll(request.Until, ":", "")); err != nil {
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
	through, err := parseThrough(request.Through, now)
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

func parseThrough(value string, now time.Time) (string, error) {
	if strings.TrimSpace(value) == "" {
		return "", nil
	}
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

func (o Override) Schedule() (Schedule, error) {
	from, err := parseClock(o.From)
	if err != nil {
		return Schedule{}, err
	}
	until, err := parseClock(o.Until)
	if err != nil {
		return Schedule{}, err
	}
	days := map[int]bool{}
	for _, day := range o.Days {
		days[day] = true
	}
	schedule := Schedule{Days: days, From: from, Until: until, Slack: o.SlackMinutes}
	return schedule, schedule.Validate()
}

func (o Override) Expired(now time.Time) bool {
	return o.Through != "" && now.Format(dateLayout) > o.Through
}

func NewOverride(schedule Schedule, through string, now time.Time) Override {
	info := schedule.Info()
	return Override{
		Days:         info.Days,
		From:         strings.ReplaceAll(info.From, ":", ""),
		Until:        strings.ReplaceAll(info.Until, ":", ""),
		SlackMinutes: info.SlackMinutes,
		Through:      through,
		SetAt:        now.Format(time.RFC3339),
	}
}
