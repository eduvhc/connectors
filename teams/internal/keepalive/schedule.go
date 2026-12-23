package keepalive

import (
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"time"
)

const dateLayout = "2006-01-02"

type Schedule struct {
	Days  map[int]bool
	From  int
	Until int
	Slack int
}

func ScheduleFromEnv(get func(string) string) (Schedule, error) {
	value := func(key, fallback string) string {
		if v := strings.TrimSpace(get(key)); v != "" {
			return v
		}
		return fallback
	}
	from, err := parseClock(value("KEEP_ACTIVE_FROM", "0900"))
	if err != nil {
		return Schedule{}, fmt.Errorf("KEEP_ACTIVE_FROM: %w", err)
	}
	until, err := parseClock(value("KEEP_ACTIVE_UNTIL", "1800"))
	if err != nil {
		return Schedule{}, fmt.Errorf("KEEP_ACTIVE_UNTIL: %w", err)
	}
	if until <= from {
		return Schedule{}, fmt.Errorf("KEEP_ACTIVE_UNTIL must be after KEEP_ACTIVE_FROM")
	}
	slack, err := strconv.Atoi(value("KEEP_ACTIVE_SLACK", "0"))
	if err != nil || slack < 0 {
		return Schedule{}, fmt.Errorf("KEEP_ACTIVE_SLACK must be a number of minutes, 0 or more")
	}
	days := map[int]bool{}
	for _, field := range strings.Fields(value("KEEP_ACTIVE_DAYS", "1 2 3 4 5")) {
		day, err := strconv.Atoi(field)
		if err != nil || day < 1 || day > 7 {
			return Schedule{}, fmt.Errorf("KEEP_ACTIVE_DAYS: %q is not a day from 1 (Monday) to 7 (Sunday)", field)
		}
		days[day] = true
	}
	return Schedule{Days: days, From: from, Until: until, Slack: slack}, nil
}

func parseClock(value string) (int, error) {
	digits := strings.Replace(value, ":", "", 1)
	if len(digits) != 4 {
		return 0, fmt.Errorf("%q is not HH:MM", value)
	}
	hour, errHour := strconv.Atoi(digits[:2])
	minute, errMinute := strconv.Atoi(digits[2:])
	if errHour != nil || errMinute != nil || hour > 23 || minute > 59 {
		return 0, fmt.Errorf("%q is not HH:MM", value)
	}
	return hour*60 + minute, nil
}

func (s Schedule) window(day time.Time) (int, int) {
	seed := int64(0)
	if parsed, err := time.Parse(dateLayout, day.Format(dateLayout)); err == nil {
		seed = parsed.Unix() / 86400
	}
	draw := rand.New(rand.NewSource(seed))
	start := s.From - draw.Intn(s.Slack+1)
	end := s.Until + draw.Intn(s.Slack+1)
	return start, end
}

func (s Schedule) WorkingDay(day time.Time) bool {
	number := int(day.Weekday())
	if number == 0 {
		number = 7
	}
	return s.Days[number]
}

func (s Schedule) Inside(now time.Time) bool {
	start, end := s.window(now)
	current := now.Hour()*60 + now.Minute()
	return s.WorkingDay(now) && current >= start && current < end
}

func (s Schedule) Hours(now time.Time) string {
	start, end := s.window(now)
	return clock(start) + " to " + clock(end)
}

func (s Schedule) SinceEnd(now time.Time) (int, string, bool) {
	if s.Inside(now) {
		return 0, "", false
	}
	noon := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, now.Location())
	for offset := 0; offset < 8; offset++ {
		day := noon.AddDate(0, 0, -offset)
		if !s.WorkingDay(day) {
			continue
		}
		_, end := s.window(day)
		ended := time.Date(day.Year(), day.Month(), day.Day(), end/60, end%60, 0, 0, now.Location())
		if !ended.After(now) {
			return int(now.Sub(ended).Minutes()), ended.Format("Mon 15:04"), true
		}
	}
	return 0, "", false
}

func clock(total int) string {
	return fmt.Sprintf("%02d:%02d", total/60, total%60)
}
