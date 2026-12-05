package source

import (
	"context"
	"testing"

	"github.com/gaurangomkar/kubesince/internal/model"
	"github.com/gaurangomkar/kubesince/internal/subject"
)

type fakeSource struct{ name string }

func (f fakeSource) Name() string { return f.name }
func (f fakeSource) Available(context.Context, *Env) (bool, string) {
	return false, ""
}
func (f fakeSource) Collect(context.Context, *Env, *subject.Subject, model.Window) ([]model.Event, error) {
	return nil, nil
}

func TestSelect(t *testing.T) {
	all := []Source{fakeSource{"workload"}, fakeSource{"helm"}}
	got, err := Select(all, []string{"helm", "workload"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name() != "helm" || got[1].Name() != "workload" {
		t.Fatalf("%v", names(got))
	}
	if _, err := Select(all, []string{"nope"}); err == nil {
		t.Fatal("expected unknown source")
	}
	got, err = Select(all, nil)
	if err != nil || len(got) != 2 {
		t.Fatal(err)
	}
}

func names(ss []Source) []string {
	var out []string
	for _, s := range ss {
		out = append(out, s.Name())
	}
	return out
}
