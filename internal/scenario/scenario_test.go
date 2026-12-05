package scenario

import (
	"bytes"
	"context"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gaurangomkar/kubesince/internal/cli"
	"github.com/gaurangomkar/kubesince/internal/config"
	"github.com/gaurangomkar/kubesince/internal/model"
)

var update = flag.Bool("update", false, "rewrite golden files")

func TestScenarios(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "testdata", "scenarios", "*.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) < 7 {
		t.Fatalf("expected at least 7 scenarios, found %d", len(files))
	}
	for _, path := range files {
		path := path
		t.Run(filepath.Base(path), func(t *testing.T) {
			sc, err := Load(path)
			if err != nil {
				t.Fatal(err)
			}
			out, err := render(t, sc, "table")
			if err != nil {
				t.Fatal(err)
			}
			if sc.WantTop != "" {
				line := firstSuspect(out)
				if !strings.Contains(line, sc.WantTop) {
					t.Fatalf("top suspect %q\nwant substring %q\nfull output:\n%s", line, sc.WantTop, out)
				}
			}
			if sc.WantContains != "" && !strings.Contains(out, sc.WantContains) {
				t.Fatalf("output missing %q:\n%s", sc.WantContains, out)
			}
			for _, bad := range sc.Forbid {
				if strings.Contains(out, bad) {
					t.Fatalf("output contains forbidden %q:\n%s", bad, out)
				}
			}
			compareGolden(t, sc.Name+".table", []byte(out))
			if sc.Name == "bad-image-rollout" {
				for _, format := range []string{"timeline", "markdown", "json"} {
					extra, err := render(t, sc, format)
					if err != nil {
						t.Fatal(err)
					}
					for _, bad := range sc.Forbid {
						if strings.Contains(extra, bad) {
							t.Fatalf("%s contains forbidden %q", format, bad)
						}
					}
					compareGolden(t, sc.Name+"."+format, []byte(extra))
				}
			}
			if sc.Name == "revert-loop" {
				line := firstSuspect(out)
				if strings.Contains(line, "revision 3") {
					t.Fatalf("the revert is the top suspect:\n%s", line)
				}
			}
			if sc.Name == "quiet" && err != nil {
				t.Fatal(err)
			}
		})
	}
}

func render(t *testing.T, sc *Scenario, format string) (string, error) {
	t.Helper()
	clients, err := sc.Clients()
	if err != nil {
		return "", err
	}
	at, err := time.Parse(time.RFC3339, sc.At)
	if err != nil {
		return "", err
	}
	cfg := config.Defaults()
	if sc.Window != "" {
		d, err := time.ParseDuration(sc.Window)
		if err != nil {
			return "", err
		}
		cfg.Window = d
	}
	if sc.After != "" {
		d, err := time.ParseDuration(sc.After)
		if err != nil {
			return "", err
		}
		cfg.After = d
	}
	if sc.MinScore != nil {
		cfg.MinScore = *sc.MinScore
	}
	res, err := cli.RunWithClients(context.Background(), cli.Request{
		Target:    sc.Target,
		Namespace: sc.Namespace,
		At:        at,
		Config:    cfg,
		Clients:   clients,
		Format:    format,
		NoColor:   true,
	})
	if err != nil {
		return res.Output, err
	}
	return res.Output, nil
}

func firstSuspect(out string) string {
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, " 1.") {
			return line
		}
	}
	return ""
}

func compareGolden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("..", "..", "testdata", "scenarios", "golden", name)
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

// keep model referenced if a future assertion wants the constants.
var _ = model.ConfidenceExact
