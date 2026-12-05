package model

import "time"

// Window is the slice of time the tool looks at.
// Start is --at minus --window. End is --at plus --after. At is the incident start.
type Window struct {
	Start  time.Time
	At     time.Time
	End    time.Time
	Before time.Duration
	After  time.Duration
}

// NewWindow builds a window around at.
func NewWindow(at time.Time, before, after time.Duration) Window {
	return Window{
		Start:  at.Add(-before),
		At:     at,
		End:    at.Add(after),
		Before: before,
		After:  after,
	}
}

// Contains reports whether t falls inside the window, including the endpoints.
// A zero time is never inside.
func (w Window) Contains(t time.Time) bool {
	if t.IsZero() {
		return false
	}
	if t.Before(w.Start) || t.After(w.End) {
		return false
	}
	return true
}
