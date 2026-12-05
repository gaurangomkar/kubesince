package builtin

import "testing"

func TestSources(t *testing.T) {
	got := Sources()
	if len(got) < 7 {
		t.Fatalf("sources %d", len(got))
	}
	if got[0].Name() != "workload" || got[len(got)-1].Name() != "github" {
		t.Fatalf("order %s .. %s", got[0].Name(), got[len(got)-1].Name())
	}
}
