// Package render prints a ranked timeline as a table, a plain timeline, markdown or JSON.
package render

import (
	"fmt"
	"io"
	"sort"
	"time"

	"github.com/gaurangomkar/kubesince/internal/model"
)

// Report is a finished run, ready to print.
// Events are in score order. The timeline view sorts a copy by time.
type Report struct {
	Target  model.Ref
	At      time.Time
	Window  model.Window
	Events  []model.Event
	Top     int
	Explain bool
	Color   bool
}

// Write renders the report in format (table, timeline, markdown or json).
func Write(w io.Writer, format string, r Report) error {
	switch format {
	case "", "table":
		return writeTable(w, r, true)
	case "timeline":
		return writeTable(w, r, false)
	case "markdown":
		return writeMarkdown(w, r)
	case "json":
		return writeJSON(w, r)
	default:
		return fmt.Errorf("unknown output format %q", format)
	}
}

func chronological(events []model.Event) []model.Event {
	out := append([]model.Event(nil), events...)
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Time.Equal(out[j].Time) {
			return out[i].Time.Before(out[j].Time)
		}
		if out[i].Object.Name != out[j].Object.Name {
			return out[i].Object.Name < out[j].Object.Name
		}
		return out[i].Summary < out[j].Summary
	})
	return out
}

func topN(events []model.Event, n int) []model.Event {
	if n <= 0 || len(events) < n {
		if n <= 0 {
			return nil
		}
		return events
	}
	return events[:n]
}
