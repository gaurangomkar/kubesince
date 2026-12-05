package gitops

import (
	"context"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/runtime"

	"github.com/gaurangomkar/kubesince/internal/kube"
	"github.com/gaurangomkar/kubesince/internal/model"
	"github.com/gaurangomkar/kubesince/internal/source"
	"github.com/gaurangomkar/kubesince/internal/subject"
)

func TestHelmReleaseHistoryAndAvailable(t *testing.T) {
	ok, why := New().Available(context.Background(), &source.Env{})
	if ok || why == "" {
		t.Fatalf("%v %q", ok, why)
	}
	hr := object(map[string]any{
		"apiVersion": "helm.toolkit.fluxcd.io/v2",
		"kind":       "HelmRelease",
		"metadata":   map[string]any{"name": "checkout", "namespace": "shop"},
		"spec":       map[string]any{"targetNamespace": "shop", "releaseName": "checkout"},
		"status": map[string]any{
			"history": []any{map[string]any{
				"lastDeployed": "2026-12-05T02:00:00Z",
				"chartVersion": "1.2.3",
				"digest":       "sha256:abc",
			}},
		},
	})
	clients := kube.NewFake("shop", kube.Bundle{Dynamic: []runtime.Object{hr}})
	ok, why = New().Available(context.Background(), &source.Env{Clients: clients})
	if !ok || why != "" {
		t.Fatalf("available %v %q", ok, why)
	}
	subj := &subject.Subject{
		Target: model.Ref{Kind: "Deployment", Namespace: "shop", Name: "checkout"},
		Labels: map[string]string{"meta.helm.sh/release-name": "checkout"},
	}
	at := time.Date(2026, 12, 5, 2, 14, 0, 0, time.UTC)
	ev, err := New().Collect(context.Background(), &source.Env{Clients: clients}, subj, model.NewWindow(at, 2*time.Hour, 15*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(ev) != 1 || !strings.Contains(ev[0].Summary, "1.2.3") {
		t.Fatalf("%#v", ev)
	}
	if ev[0].Confidence != model.ConfidenceExact {
		t.Fatalf("confidence %s", ev[0].Confidence)
	}
}
