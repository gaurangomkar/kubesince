package render

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gaurangomkar/kubesince/internal/model"
)

var update = flag.Bool("update", false, "rewrite golden files")

func TestRenderers(t *testing.T) {
	at := time.Date(2026, 12, 5, 2, 14, 0, 0, time.UTC)
	report := Report{
		Target: model.Ref{Kind: "Deployment", Namespace: "shop", Name: "checkout"},
		At:     at,
		Window: model.NewWindow(at, 2*time.Hour, 15*time.Minute),
		Top:    3,
		Events: []model.Event{
			{
				Time:       time.Date(2026, 12, 5, 2, 12, 41, 0, time.UTC),
				Source:     model.SourceWorkload,
				Kind:       model.KindImageChange,
				Object:     model.Ref{Kind: "Deployment", Namespace: "shop", Name: "checkout"},
				Summary:    "image app 1.8.2 -> 1.9.0, revision 14",
				Headline:   "image app 1.8.2 -> 1.9.0 (ReplicaSet checkout-7c9d, revision 14)",
				Confidence: model.ConfidenceExact,
				Relation:   model.RelationTarget,
				Score:      0.9554,
				Factors:    model.Factors{Scope: 1, Kind: 1, Time: 0.9554, Confidence: 1},
			},
			{
				Time:       time.Date(2026, 12, 5, 2, 9, 10, 0, time.UTC),
				Source:     model.SourceFieldMgr,
				Kind:       model.KindConfigWrite,
				Object:     model.Ref{Kind: "ConfigMap", Namespace: "shop", Name: "checkout-env"},
				Summary:    "written by argocd-controller (key PAYMENTS_URL)",
				Headline:   "ConfigMap checkout-env written by argocd-controller (key PAYMENTS_URL)",
				Confidence: model.ConfidenceLastWriter,
				Relation:   model.RelationDependency,
				Score:      0.4331,
				Factors:    model.Factors{Scope: 0.8, Kind: 0.8, Time: 0.8457, Confidence: 0.8},
			},
		},
	}
	for _, format := range []string{"table", "timeline", "markdown", "json"} {
		t.Run(format, func(t *testing.T) {
			var buf bytes.Buffer
			if err := Write(&buf, format, report); err != nil {
				t.Fatal(err)
			}
			compareGolden(t, format, buf.Bytes())
		})
	}
	t.Run("explain", func(t *testing.T) {
		report.Explain = true
		var buf bytes.Buffer
		if err := Write(&buf, "table", report); err != nil {
			t.Fatal(err)
		}
		compareGolden(t, "explain", buf.Bytes())
	})
}

func TestQuiet(t *testing.T) {
	at := time.Date(2026, 12, 5, 2, 14, 0, 0, time.UTC)
	var buf bytes.Buffer
	err := Write(&buf, "table", Report{
		Target: model.Ref{Kind: "Deployment", Namespace: "shop", Name: "checkout"},
		At:     at,
		Window: model.NewWindow(at, 2*time.Hour, 15*time.Minute),
		Top:    3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(buf.Bytes(), []byte("No changes found in this window.")) {
		t.Fatalf("got %s", buf.String())
	}
}

func compareGolden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("..", "..", "testdata", "render", name+".golden")
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s: %v (run with -update)", path, err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("golden %s mismatch\n got:\n%s\nwant:\n%s", name, got, want)
	}
}
