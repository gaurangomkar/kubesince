package render

import (
	"encoding/json"
	"io"
	"strconv"
	"time"

	"github.com/gaurangomkar/kubesince/internal/model"
)

type jsonScore float64

func (s jsonScore) MarshalJSON() ([]byte, error) {
	return []byte(strconv.FormatFloat(float64(s), 'f', 4, 64)), nil
}

type jsonReport struct {
	Target   model.Ref   `json:"target"`
	Incident time.Time   `json:"incident"`
	Window   jsonWindow  `json:"window"`
	Suspects []jsonEvent `json:"suspects"`
	Timeline []jsonEvent `json:"timeline"`
}

type jsonWindow struct {
	Start  time.Time `json:"start"`
	End    time.Time `json:"end"`
	Before string    `json:"before"`
	After  string    `json:"after"`
}

type jsonEvent struct {
	Time       time.Time         `json:"time"`
	Source     string            `json:"source"`
	Kind       model.Kind        `json:"kind"`
	Object     model.Ref         `json:"object"`
	Summary    string            `json:"summary"`
	Headline   string            `json:"headline,omitempty"`
	Confidence model.Confidence  `json:"confidence"`
	Relation   model.Relation    `json:"relation"`
	Score      jsonScore         `json:"score"`
	Details    map[string]string `json:"details,omitempty"`
	Rules      []string          `json:"rules,omitempty"`
	Explain    string            `json:"explain,omitempty"`
}

func writeJSON(w io.Writer, r Report) error {
	rep := jsonReport{
		Target:   r.Target,
		Incident: r.At.UTC(),
		Window: jsonWindow{
			Start:  r.Window.Start.UTC(),
			End:    r.Window.End.UTC(),
			Before: model.FormatDuration(r.Window.Before),
			After:  model.FormatDuration(r.Window.After),
		},
		Suspects: toJSON(topN(r.Events, r.Top), r.Explain),
		Timeline: toJSON(chronological(r.Events), r.Explain),
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rep); err != nil {
		return err
	}
	return nil
}

func toJSON(events []model.Event, explain bool) []jsonEvent {
	if events == nil {
		return []jsonEvent{}
	}
	out := make([]jsonEvent, 0, len(events))
	for _, e := range events {
		item := jsonEvent{
			Time:       e.Time.UTC(),
			Source:     e.Source,
			Kind:       e.Kind,
			Object:     e.Object,
			Summary:    e.Summary,
			Headline:   e.Headline,
			Confidence: e.Confidence,
			Relation:   e.Relation,
			Score:      jsonScore(e.Score),
			Details:    e.Details,
			Rules:      e.Rules,
		}
		if explain {
			item.Explain = e.Explain()
		}
		out = append(out, item)
	}
	return out
}
