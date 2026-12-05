package model

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var clockRe = regexp.MustCompile(`^(\d{1,2}):(\d{2})(?::(\d{2}))?$`)

// ParseAt interprets an incident time.
//
//	empty or "now"  -> now
//	RFC3339          -> that instant
//	"14:05"          -> today in now's location
//	"40m"            -> now minus that duration
func ParseAt(input string, now time.Time) (time.Time, error) {
	input = strings.TrimSpace(input)
	if input == "" || input == "now" {
		return now, nil
	}
	if t, err := time.Parse(time.RFC3339, input); err == nil {
		return t, nil
	}
	if t, err := time.Parse(time.RFC3339Nano, input); err == nil {
		return t, nil
	}
	if t, ok, err := parseClock(input, now); ok || err != nil {
		return t, err
	}
	d, err := time.ParseDuration(input)
	if err != nil {
		return time.Time{}, fmt.Errorf("cannot parse time %q (want RFC3339, HH:MM, or a duration like 40m)", input)
	}
	if d < 0 {
		return time.Time{}, fmt.Errorf("duration must not be negative: %s", input)
	}
	return now.Add(-d), nil
}

func parseClock(input string, now time.Time) (time.Time, bool, error) {
	m := clockRe.FindStringSubmatch(input)
	if m == nil {
		return time.Time{}, false, nil
	}
	hour, _ := strconv.Atoi(m[1])
	min, _ := strconv.Atoi(m[2])
	sec := 0
	if m[3] != "" {
		sec, _ = strconv.Atoi(m[3])
	}
	if hour > 23 || min > 59 || sec > 59 {
		return time.Time{}, true, fmt.Errorf("cannot parse time %q (clock is out of range)", input)
	}
	t := time.Date(now.Year(), now.Month(), now.Day(), hour, min, sec, 0, now.Location())
	return t, true, nil
}

// FormatDuration prints a duration the way the header wants it: 2h, 15m, 1h30m.
func FormatDuration(d time.Duration) string {
	if d < 0 {
		d = -d
	}
	if d%time.Hour == 0 && d != 0 {
		return fmt.Sprintf("%dh", int(d/time.Hour))
	}
	if d%time.Minute == 0 && d != 0 {
		h := d / time.Hour
		m := (d % time.Hour) / time.Minute
		if h > 0 {
			return fmt.Sprintf("%dh%dm", h, m)
		}
		return fmt.Sprintf("%dm", m)
	}
	return d.String()
}

// Truncate shortens s to n bytes and adds an ellipsis when it cuts.
func Truncate(s string, n int) string {
	if n <= 0 || len(s) <= n {
		return s
	}
	if n <= 3 {
		return s[:n]
	}
	return s[:n-3] + "..."
}
