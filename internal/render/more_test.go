package render

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/gaurangomkar/kubesince/internal/model"
)

func TestCategoriesAndColor(t *testing.T) {
	at := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	kinds := []model.Event{
		{Kind: model.KindRollout, Object: model.Ref{Kind: "Deployment", Name: "a"}, Summary: "roll", Score: 0.8, Confidence: model.ConfidenceExact, Time: at},
		{Kind: model.KindScale, Object: model.Ref{Kind: "HorizontalPodAutoscaler", Name: "a"}, Summary: "scale", Score: 0.5, Confidence: model.ConfidenceExact, Time: at.Add(time.Second)},
		{Kind: model.KindHelmRelease, Object: model.Ref{Name: "a"}, Summary: "helm", Score: 0.2, Confidence: model.ConfidenceExact, Time: at.Add(2 * time.Second)},
		{Kind: model.KindGitOpsSync, Object: model.Ref{Name: "a"}, Summary: "git", Score: 0.2, Confidence: model.ConfidenceApproximate, Time: at.Add(3 * time.Second)},
		{Kind: model.KindNodeChange, Object: model.Ref{Name: "n"}, Summary: "node", Score: 0.2, Confidence: model.ConfidenceExact, Time: at.Add(4 * time.Second)},
		{Kind: model.KindDeploy, Object: model.Ref{Name: "d"}, Summary: "deploy | prod", Score: 0.2, Confidence: model.ConfidenceExact, Time: at.Add(5 * time.Second)},
		{Kind: model.KindMerge, Object: model.Ref{Name: "m"}, Summary: "merge", Score: 0.2, Confidence: model.ConfidenceExact, Time: at.Add(6 * time.Second)},
		{Kind: model.KindWarningEvent, Object: model.Ref{Name: "e"}, Summary: "warn", Score: 0.2, Confidence: model.ConfidenceExact, Time: at.Add(7 * time.Second)},
		{Kind: model.KindEviction, Object: model.Ref{Kind: "Pod", Name: "p"}, Summary: "gone", Score: 0.2, Confidence: model.ConfidenceExact, Time: at.Add(8 * time.Second), Rules: []string{"after"}},
		{Kind: "", Object: model.Ref{Name: "z"}, Summary: "other", Score: 0.1, Time: at.Add(9 * time.Second)},
	}
	report := Report{
		Target: model.Ref{Kind: "Deployment", Namespace: "shop", Name: "checkout"},
		At:     at, Window: model.NewWindow(at, time.Hour, time.Minute),
		Events: kinds, Top: 2, Explain: true, Color: true,
	}
	for _, format := range []string{"table", "timeline", "markdown", "json"} {
		var buf bytes.Buffer
		if err := Write(&buf, format, report); err != nil {
			t.Fatal(format, err)
		}
		if buf.Len() == 0 {
			t.Fatalf("%s empty", format)
		}
	}
	var md bytes.Buffer
	if err := Write(&md, "markdown", report); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md.String(), `deploy \| prod`) {
		t.Fatalf("pipe not escaped:\n%s", md.String())
	}
	var quiet bytes.Buffer
	empty := report
	empty.Events = nil
	empty.Color = false
	if err := Write(&quiet, "markdown", empty); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(quiet.String(), "No changes found") {
		t.Fatal(quiet.String())
	}
	if err := Write(&quiet, "json", empty); err != nil {
		t.Fatal(err)
	}
	if err := Write(&quiet, "nope", empty); err == nil {
		t.Fatal("expected unknown format to fail")
	}
	if paint("0.10", 0.1, false) != "0.10" {
		t.Fatal("color off")
	}
	if !strings.Contains(paint("0.80", 0.8, true), "0.80") {
		t.Fatal("color on")
	}
}
