// Package rank scores events and applies the rollback, restart, grace and collapse rules.
package rank

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/gaurangomkar/kubesince/internal/model"
)

// Options holds the weights for one run. Zero values fall back to the defaults
// in model, except Grace, which may be zero.
type Options struct {
	At                 time.Time
	HalfLife           time.Duration
	Grace              time.Duration
	AfterWeight        float64
	GraceMultiplier    float64
	RollbackMultiplier float64
	UndoneMultiplier   float64
	RestartWeight      float64
	Collapse           time.Duration
	Scope              map[model.Relation]float64
	Kind               map[model.Kind]float64
	Confidence         map[model.Confidence]float64
}

// Apply scores, marks rollbacks and restarts, collapses near-duplicates and sorts.
// Sort order is score descending, then time descending, then object name ascending.
func Apply(in []model.Event, opt Options) []model.Event {
	opt = opt.normalized()
	events := make([]model.Event, len(in))
	for i := range in {
		events[i] = in[i].Clone()
		applyBase(&events[i], opt)
	}
	markRollbacks(events, opt)
	for i := range events {
		events[i].Score = round4(events[i].Factors.Product())
	}
	events = collapse(events, opt.Collapse)
	sortEvents(events)
	return events
}

func (o Options) normalized() Options {
	if o.HalfLife <= 0 {
		o.HalfLife = model.DefaultHalfLife
	}
	if o.GraceMultiplier == 0 {
		o.GraceMultiplier = model.DefaultGraceMultiplier
	}
	if o.AfterWeight == 0 {
		o.AfterWeight = model.DefaultAfterWeight
	}
	if o.RollbackMultiplier == 0 {
		o.RollbackMultiplier = model.DefaultRollbackMultiplier
	}
	if o.UndoneMultiplier == 0 {
		o.UndoneMultiplier = model.DefaultUndoneMultiplier
	}
	if o.RestartWeight == 0 {
		o.RestartWeight = model.DefaultRestartWeight
	}
	if o.Collapse == 0 {
		o.Collapse = model.DefaultCollapse
	}
	return o
}

func applyBase(e *model.Event, opt Options) {
	e.Factors.Scope = lookupScope(e.Relation, opt)
	e.Factors.Kind = lookupKind(e, opt)
	e.Factors.Confidence = lookupConf(e.Confidence, opt)
	tw, grace := timeWeight(e.Time, opt)
	e.Factors.Time = tw
	if grace {
		e.Factors.Extra = append(e.Factors.Extra, model.Factor{Name: "grace", Value: opt.GraceMultiplier})
		e.Rules = append(e.Rules, "grace")
	}
	if e.Time.After(opt.At) {
		e.Rules = append(e.Rules, "after")
	}
}

func lookupScope(rel model.Relation, opt Options) float64 {
	if opt.Scope != nil {
		if v, ok := opt.Scope[rel]; ok {
			return v
		}
	}
	return model.DefaultScope(rel)
}

func lookupKind(e *model.Event, opt Options) float64 {
	if isRestartOnly(e.Detail("changes")) {
		e.Rules = append(e.Rules, "restart")
		return opt.RestartWeight
	}
	if opt.Kind != nil {
		if v, ok := opt.Kind[e.Kind]; ok {
			return v
		}
	}
	return model.DefaultKindWeight(e.Kind)
}

func lookupConf(c model.Confidence, opt Options) float64 {
	if opt.Confidence != nil {
		if v, ok := opt.Confidence[c]; ok {
			return v
		}
	}
	return model.DefaultConfidenceWeight(c)
}

func timeWeight(t time.Time, opt Options) (float64, bool) {
	if !t.Before(opt.At) {
		if t.After(opt.At) {
			return opt.AfterWeight, false
		}
		return 1, false
	}
	age := opt.At.Sub(t)
	w := math.Pow(0.5, age.Seconds()/opt.HalfLife.Seconds())
	if opt.Grace > 0 && age <= opt.Grace {
		return w, true
	}
	return w, false
}

// isRestartOnly reports a rollout whose template diff is only the hash or the restart annotation.
func isRestartOnly(changes string) bool {
	changes = strings.TrimSpace(changes)
	if changes == "" {
		return false
	}
	for _, p := range strings.Split(changes, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if p != "pod-template-hash" && p != "kubectl.kubernetes.io/restartedAt" {
			return false
		}
	}
	return true
}

func markRollbacks(events []model.Event, opt Options) {
	for i := range events {
		e := &events[i]
		if e.Source != model.SourceWorkload {
			continue
		}
		tmpl := e.Detail("template")
		prev2 := e.Detail("prev2_template")
		prev := e.Detail("prev_template")
		if tmpl == "" || prev2 == "" || tmpl != prev2 || prev == "" || prev == tmpl {
			continue
		}
		e.Rules = append(e.Rules, "rollback")
		e.Factors.Extra = append(e.Factors.Extra, model.Factor{Name: "rollback", Value: opt.RollbackMultiplier})
		if !opt.At.Before(e.Time) {
			continue
		}
		prevRev := e.Detail("prev_revision")
		if prevRev == "" {
			continue
		}
		for j := range events {
			if j == i || events[j].Source != model.SourceWorkload {
				continue
			}
			if events[j].Object.Key() != e.Object.Key() || events[j].Detail("revision") != prevRev {
				continue
			}
			if hasRule(events[j].Rules, "undone") {
				continue
			}
			events[j].Rules = append(events[j].Rules, "undone")
			events[j].Factors.Extra = append(events[j].Factors.Extra, model.Factor{Name: "undone", Value: opt.UndoneMultiplier})
		}
	}
}

func hasRule(rules []string, name string) bool {
	for _, r := range rules {
		if r == name {
			return true
		}
	}
	return false
}

func collapse(events []model.Event, window time.Duration) []model.Event {
	if len(events) < 2 || window <= 0 {
		return events
	}
	sorted := append([]model.Event(nil), events...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if !sorted[i].Time.Equal(sorted[j].Time) {
			return sorted[i].Time.Before(sorted[j].Time)
		}
		return sorted[i].Object.Name < sorted[j].Object.Name
	})
	groups := map[string][]model.Event{}
	var keys []string
	for _, e := range sorted {
		k := e.Source + "|" + e.Object.Key()
		if _, ok := groups[k]; !ok {
			keys = append(keys, k)
		}
		groups[k] = append(groups[k], e)
	}
	var out []model.Event
	for _, k := range keys {
		items := groups[k]
		var cur []model.Event
		flush := func() {
			if len(cur) == 0 {
				return
			}
			out = append(out, merge(cur))
			cur = nil
		}
		for _, e := range items {
			if len(cur) == 0 {
				cur = []model.Event{e}
				continue
			}
			if e.Time.Sub(cur[len(cur)-1].Time) <= window {
				cur = append(cur, e)
				continue
			}
			flush()
			cur = []model.Event{e}
		}
		flush()
	}
	return out
}

func merge(items []model.Event) model.Event {
	if len(items) == 1 {
		return items[0]
	}
	best := items[0]
	for _, e := range items[1:] {
		if e.Score > best.Score || (e.Score == best.Score && e.Time.After(best.Time)) {
			best = e
		}
	}
	out := best.Clone()
	out.Time = items[0].Time
	var parts []string
	seen := map[string]struct{}{}
	for _, e := range items {
		if e.Summary == "" {
			continue
		}
		if _, ok := seen[e.Summary]; ok {
			continue
		}
		seen[e.Summary] = struct{}{}
		parts = append(parts, e.Summary)
	}
	out.Summary = strings.Join(parts, "; ")
	if !hasRule(out.Rules, "collapsed") {
		out.Rules = append(out.Rules, "collapsed")
	}
	if out.Details == nil {
		out.Details = map[string]string{}
	}
	for _, e := range items {
		for k, v := range e.Details {
			if _, ok := out.Details[k]; !ok {
				out.Details[k] = v
			}
		}
	}
	return out
}

func sortEvents(events []model.Event) {
	sort.SliceStable(events, func(i, j int) bool {
		if events[i].Score != events[j].Score {
			return events[i].Score > events[j].Score
		}
		if !events[i].Time.Equal(events[j].Time) {
			return events[i].Time.After(events[j].Time)
		}
		if events[i].Object.Name != events[j].Object.Name {
			return events[i].Object.Name < events[j].Object.Name
		}
		return events[i].Summary < events[j].Summary
	})
}

func round4(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*10000) / 10000
}
