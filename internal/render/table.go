package render

import (
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/gaurangomkar/kubesince/internal/model"
)

func writeTable(w io.Writer, r Report, withSuspects bool) error {
	if _, err := fmt.Fprintf(w, "Target: %s    Incident: %s    Window: %s\n",
		r.Target, instant(r.At), model.FormatDuration(r.Window.Before)); err != nil {
		return err
	}
	if len(r.Events) == 0 {
		_, err := fmt.Fprintln(w, "\nNo changes found in this window.")
		return err
	}
	if withSuspects {
		if err := writeSuspects(w, r); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintln(w, "\nTimeline"); err != nil {
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, e := range chronological(r.Events) {
		if _, err := fmt.Fprintf(tw, " %s\t%s\t%s\t%s%s\n",
			clock(e.Time, r.At), category(e), e.Object.Name, e.Summary, confidenceTag(e)); err != nil {
			return err
		}
		if r.Explain {
			if _, err := fmt.Fprintf(tw, "\t\t\t%s\n", e.Explain()); err != nil {
				return err
			}
		}
	}
	return tw.Flush()
}

func writeSuspects(w io.Writer, r Report) error {
	if _, err := fmt.Fprintln(w, "\nTop suspects"); err != nil {
		return err
	}
	for i, e := range topN(r.Events, r.Top) {
		line := fmt.Sprintf(" %d. %s  %s   score %s  %s\n",
			i+1, clock(e.Time, r.At), e.HeadlineText(), paint(scoreText(e.Score), e.Score, r.Color), e.Confidence)
		if _, err := io.WriteString(w, line); err != nil {
			return err
		}
		if r.Explain {
			if _, err := fmt.Fprintf(w, "    %s\n", e.Explain()); err != nil {
				return err
			}
		}
	}
	return nil
}
