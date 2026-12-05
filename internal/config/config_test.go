package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gaurangomkar/kubesince/internal/model"
)

func TestDefaults(t *testing.T) {
	c := Defaults()
	if c.Window != 2*time.Hour || c.After != 15*time.Minute || c.HalfLife != 20*time.Minute {
		t.Fatalf("unexpected durations: %+v", c)
	}
	if c.Grace != 30*time.Second || c.MinScore != 0.1 || c.Top != 3 {
		t.Fatalf("unexpected ranking defaults: %+v", c)
	}
	if c.KindWeight(model.KindImageChange) != 1 || c.KindWeight(model.KindScale) != 0.35 {
		t.Fatal("kind weights drifted from the defaults")
	}
	if c.ScopeWeight(model.RelationDependency) != 0.8 {
		t.Fatal("scope weight drifted")
	}
	if c.ConfidenceWeight(model.ConfidenceLastWriter) != 0.8 {
		t.Fatal("confidence weight drifted")
	}
}

func TestLoadFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "k.yaml")
	body := []byte(`
namespace: shop
window: 90m
after: 5m
minScore: 0.2
top: 5
githubRepo: acme/checkout
showValues: true
output: json
weights:
  kind:
    scale: 0.5
  scope:
    dependency: 0.7
`)
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Namespace != "shop" || c.Window != 90*time.Minute || c.After != 5*time.Minute {
		t.Fatalf("durations/namespace: %+v", c)
	}
	if c.MinScore != 0.2 || c.Top != 5 || c.GithubRepo != "acme/checkout" || !c.ShowValues {
		t.Fatalf("scalars: %+v", c)
	}
	if c.Output != "json" {
		t.Fatalf("output %q", c.Output)
	}
	if c.KindWeight(model.KindScale) != 0.5 {
		t.Fatalf("scale weight %v", c.KindWeight(model.KindScale))
	}
	if c.KindWeight(model.KindImageChange) != 1 {
		t.Fatal("unspecified kind weight should stay at the default")
	}
	if c.ScopeWeight(model.RelationDependency) != 0.7 {
		t.Fatalf("dependency scope %v", c.ScopeWeight(model.RelationDependency))
	}
	if c.HalfLife != model.DefaultHalfLife {
		t.Fatal("halfLife should stay at the default when the file omits it")
	}
}

func TestLoadRejectsBadValues(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(path, []byte("window: nope\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected a parse error")
	}
	if err := os.WriteFile(path, []byte("minScore: 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected minScore to be rejected")
	}
	if err := os.WriteFile(path, []byte("output: xml\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected output to be rejected")
	}
}

func TestLoadMissingExplicitPath(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "nope.yaml")); err == nil {
		t.Fatal("expected a missing-file error")
	}
}
