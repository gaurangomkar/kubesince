package rank

import (
	"math"
	"testing"
	"time"

	"github.com/gaurangomkar/kubesince/internal/model"
)

func at() time.Time { return time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC) }

func base(t time.Time, kind model.Kind, rel model.Relation, conf model.Confidence, name string) model.Event {
	return model.Event{
		Time:       t,
		Kind:       kind,
		Relation:   rel,
		Confidence: conf,
		Object:     model.Ref{Kind: "Deployment", Namespace: "shop", Name: name},
		Summary:    name,
		Source:     "other",
	}
}

func TestHalfLifeGraceAndAfter(t *testing.T) {
	when := at()
	half := base(when.Add(-20*time.Minute), model.KindImageChange, model.RelationTarget, model.ConfidenceExact, "half")
	grace := base(when.Add(-10*time.Second), model.KindImageChange, model.RelationTarget, model.ConfidenceExact, "grace")
	after := base(when.Add(time.Minute), model.KindWarningEvent, model.RelationTarget, model.ConfidenceExact, "after")
	exact := base(when, model.KindImageChange, model.RelationTarget, model.ConfidenceExact, "now")
	got := Apply([]model.Event{half, grace, after, exact}, Options{At: when, Grace: 30 * time.Second})

	byName := map[string]model.Event{}
	for _, e := range got {
		byName[e.Object.Name] = e
	}
	if math.Abs(byName["half"].Score-0.5) > 0.0001 {
		t.Fatalf("half-life score %v", byName["half"].Score)
	}
	decay := math.Pow(0.5, 10.0/1200.0)
	wantGrace := round4(decay * model.DefaultGraceMultiplier)
	if math.Abs(byName["grace"].Score-wantGrace) > 0.0001 {
		t.Fatalf("grace score %v want %v", byName["grace"].Score, wantGrace)
	}
	if !hasRule(byName["grace"].Rules, "grace") {
		t.Fatal("grace rule missing")
	}
	if math.Abs(byName["after"].Score-round4(0.2*model.DefaultAfterWeight)) > 0.0001 {
		t.Fatalf("after score %v", byName["after"].Score)
	}
	if !hasRule(byName["after"].Rules, "after") {
		t.Fatal("after rule missing")
	}
	if byName["now"].Score != 1 {
		t.Fatalf("event at the incident should score 1, got %v", byName["now"].Score)
	}
	if got[0].Object.Name != "now" {
		t.Fatalf("highest score should sort first, got %s", got[0].Object.Name)
	}
}

func TestRestartWeight(t *testing.T) {
	when := at()
	noop := base(when, model.KindRollout, model.RelationTarget, model.ConfidenceExact, "restarted")
	noop.Details = map[string]string{"changes": "pod-template-hash,kubectl.kubernetes.io/restartedAt"}
	real := base(when, model.KindRollout, model.RelationTarget, model.ConfidenceExact, "real")
	real.Details = map[string]string{"changes": "image,kubectl.kubernetes.io/restartedAt"}
	real.Kind = model.KindImageChange
	got := Apply([]model.Event{noop, real}, Options{At: when})
	byName := map[string]model.Event{}
	for _, e := range got {
		byName[e.Object.Name] = e
	}
	if math.Abs(byName["restarted"].Factors.Kind-model.DefaultRestartWeight) > 0.0001 {
		t.Fatalf("restart kind weight %v", byName["restarted"].Factors.Kind)
	}
	if !hasRule(byName["restarted"].Rules, "restart") {
		t.Fatal("restart rule missing")
	}
	if byName["real"].Factors.Kind != 1 {
		t.Fatalf("image change should keep kind weight 1, got %v", byName["real"].Factors.Kind)
	}
}

func TestRollback(t *testing.T) {
	when := at()
	obj := model.Ref{Kind: "Deployment", Namespace: "shop", Name: "checkout"}
	rev := func(n, tmpl, prev, prev2 string, ts time.Time) model.Event {
		return model.Event{
			Time: ts, Source: model.SourceWorkload, Kind: model.KindImageChange,
			Object: obj, Relation: model.RelationTarget, Confidence: model.ConfidenceExact,
			Summary: "revision " + n,
			Details: map[string]string{
				"revision": n, "template": tmpl, "prev_template": prev,
				"prev2_template": prev2, "prev_revision": prevRev(n),
			},
		}
	}
	events := []model.Event{
		rev("1", "A", "", "", when.Add(-90*time.Minute)),
		rev("2", "B", "A", "", when.Add(-20*time.Minute)),
		rev("3", "A", "B", "A", when.Add(-5*time.Minute)),
	}
	got := Apply(events, Options{At: when, Grace: 30 * time.Second})
	if got[0].Summary != "revision 2" {
		t.Fatalf("revert should not be the top suspect, top=%s score=%v", got[0].Summary, got[0].Score)
	}
	var rollback model.Event
	for _, e := range got {
		if e.Summary == "revision 3" {
			rollback = e
		}
		if e.Summary == "revision 2" && hasRule(e.Rules, "undone") {
			t.Fatal("undone should not apply when the incident is after the rollback")
		}
	}
	if !hasRule(rollback.Rules, "rollback") {
		t.Fatal("revision 3 should be marked rollback")
	}
	baseTime := math.Pow(0.5, (5*time.Minute).Seconds()/(20*time.Minute).Seconds())
	want := round4(baseTime * model.DefaultRollbackMultiplier)
	if math.Abs(rollback.Score-want) > 0.0001 {
		t.Fatalf("rollback score %v want %v", rollback.Score, want)
	}

	// Incident starts before the rollback, so the change it undid is cut in half.
	undoneCase := []model.Event{
		rev("2", "B", "A", "", when.Add(-10*time.Minute)),
		rev("3", "A", "B", "A", when.Add(5*time.Minute)),
	}
	got = Apply(undoneCase, Options{At: when, Grace: 30 * time.Second})
	var bad, fix model.Event
	for _, e := range got {
		switch e.Summary {
		case "revision 2":
			bad = e
		case "revision 3":
			fix = e
		}
	}
	if !hasRule(bad.Rules, "undone") {
		t.Fatal("expected undone on the change the rollback reverted")
	}
	if !hasRule(fix.Rules, "rollback") || !hasRule(fix.Rules, "after") {
		t.Fatalf("fix rules %v", fix.Rules)
	}
	decay := math.Pow(0.5, (10*time.Minute).Seconds()/(20*time.Minute).Seconds())
	wantBad := round4(decay * model.DefaultUndoneMultiplier)
	if math.Abs(bad.Score-wantBad) > 0.0001 {
		t.Fatalf("undone score %v want %v", bad.Score, wantBad)
	}
}

func TestCollapse(t *testing.T) {
	when := at()
	obj := model.Ref{Kind: "Pod", Namespace: "shop", Name: "checkout-a"}
	mk := func(ts time.Time, summary string) model.Event {
		return model.Event{
			Time: ts, Source: model.SourceEvents, Kind: model.KindWarningEvent,
			Object: obj, Relation: model.RelationTarget, Confidence: model.ConfidenceExact,
			Summary: summary,
		}
	}
	close := Apply([]model.Event{
		mk(when.Add(-2*time.Minute), "first"),
		mk(when.Add(-90*time.Second), "second"),
	}, Options{At: when, Collapse: time.Minute})
	if len(close) != 1 {
		t.Fatalf("expected one collapsed line, got %d", len(close))
	}
	if !hasRule(close[0].Rules, "collapsed") {
		t.Fatal("collapsed rule missing")
	}
	if close[0].Summary != "first; second" {
		t.Fatalf("summary %q", close[0].Summary)
	}

	far := Apply([]model.Event{
		mk(when.Add(-2*time.Minute), "first"),
		mk(when.Add(-2*time.Minute+61*time.Second), "second"),
	}, Options{At: when, Collapse: time.Minute})
	if len(far) != 2 {
		t.Fatalf("61s apart should stay split, got %d", len(far))
	}
}

func TestTieBreak(t *testing.T) {
	t1 := at()
	t2 := t1.Add(time.Minute)
	events := []model.Event{
		{Score: 0.5, Time: t1, Object: model.Ref{Name: "b"}, Summary: "b"},
		{Score: 0.5, Time: t2, Object: model.Ref{Name: "c"}, Summary: "c"},
		{Score: 0.9, Time: t1, Object: model.Ref{Name: "z"}, Summary: "z"},
		{Score: 0.5, Time: t2, Object: model.Ref{Name: "a"}, Summary: "a"},
	}
	sortEvents(events)
	var got []string
	for _, e := range events {
		got = append(got, e.Object.Name)
	}
	want := []string{"z", "a", "c", "b"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order %v want %v", got, want)
		}
	}
}

func TestScopeAndConfidence(t *testing.T) {
	when := at()
	dep := base(when, model.KindConfigWrite, model.RelationDependency, model.ConfidenceLastWriter, "cm")
	got := Apply([]model.Event{dep}, Options{At: when})
	want := round4(0.8 * 0.8 * 1 * 0.8)
	if math.Abs(got[0].Score-want) > 0.0001 {
		t.Fatalf("score %v want %v", got[0].Score, want)
	}
}

func prevRev(n string) string {
	if n == "1" {
		return ""
	}
	return string(rune(n[0] - 1))
}
