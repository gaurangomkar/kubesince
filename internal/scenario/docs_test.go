package scenario

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/gaurangomkar/kubesince/internal/config"
	"github.com/gaurangomkar/kubesince/internal/model"
)

func TestReadmeSample(t *testing.T) {
	readme, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	golden, err := os.ReadFile(filepath.Join("..", "..", "testdata", "scenarios", "golden", "bad-image-rollout.table"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(readme, bytes.TrimRight(golden, "\n")) {
		t.Fatal("README sample does not match testdata/scenarios/golden/bad-image-rollout.table")
	}
}

func TestExamplesMatch(t *testing.T) {
	pairs := [][2]string{
		{"bad-image-rollout.table", "bad-image-rollout.table"},
		{"bad-image-rollout.timeline", "bad-image-rollout.timeline"},
		{"bad-image-rollout.markdown", "bad-image-rollout.markdown"},
		{"bad-image-rollout.json", "bad-image-rollout.json"},
	}
	for _, pair := range pairs {
		got, err := os.ReadFile(filepath.Join("..", "..", "examples", "outputs", pair[0]))
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join("..", "..", "testdata", "scenarios", "golden", pair[1]))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("examples/outputs/%s drifted from the golden file", pair[0])
		}
	}
	rbac, err := os.ReadFile(filepath.Join("..", "..", "examples", "rbac.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	deploy, err := os.ReadFile(filepath.Join("..", "..", "deploy", "rbac.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(rbac, deploy) {
		t.Fatal("examples/rbac.yaml and deploy/rbac.yaml differ")
	}
}

func TestExampleConfigParses(t *testing.T) {
	cfg, err := config.Load(filepath.Join("..", "..", "examples", "kubesince.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Window.String() != "2h0m0s" || cfg.Output != "table" || cfg.MinScore != 0.1 {
		t.Fatalf("%+v", cfg)
	}
	if cfg.KindWeight(model.KindImageChange) != 1 {
		t.Fatal("example kind weight")
	}
}
