package render

import (
	"fmt"
	"io"

	"github.com/gaurangomkar/kubesince/internal/model"
)

func writeMarkdown(w io.Writer, r Report) error {
	if _, err := fmt.Fprintf(w, "# What changed: %s\n\n", r.Target); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "Incident start: %s\n\n", instant(r.At)); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "Window: %s before, %s after\n\n",
		model.FormatDuration(r.Window.Before), model.FormatDuration(r.Window.After)); err != nil {
		return err
	}
	if len(r.Events) == 0 {
		_, err := fmt.Fprintln(w, "No changes found in this window.")
		return err
	}
	if _, err := fmt.Fprintln(w, "## Top suspects"); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(w); err != nil {
		return err
	}
	for i, e := range topN(r.Events, r.Top) {
		if _, err := fmt.Fprintf(w, "%d. **%s** %s — score %s, %s\n",
			i+1, clock(e.Time, r.At), e.HeadlineText(), scoreText(e.Score), e.Confidence); err != nil {
			return err
		}
		if r.Explain {
			if _, err := fmt.Fprintf(w, "   `%s`\n", e.Explain()); err != nil {
				return err
			}
		}
	}
	if _, err := fmt.Fprintln(w, "\n## Timeline"); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(w, "\n| Time | Kind | Object | What | Confidence |"); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(w, "| --- | --- | --- | --- | --- |"); err != nil {
		return err
	}
	for _, e := range chronological(r.Events) {
		conf := string(e.Confidence)
		if conf == "" {
			conf = string(model.ConfidenceExact)
		}
		if _, err := fmt.Fprintf(w, "| %s | %s | %s | %s | %s |\n",
			clock(e.Time, r.At), category(e), e.Object.Name, escapePipe(e.Summary), conf); err != nil {
			return err
		}
	}
	return nil
}

func escapePipe(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '|' {
			out = append(out, '\\', '|')
			continue
		}
		out = append(out, s[i])
	}
	return string(out)
}
