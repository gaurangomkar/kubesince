package gitops

import (
	"context"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/gaurangomkar/kubesince/internal/kube"
	"github.com/gaurangomkar/kubesince/internal/model"
	"github.com/gaurangomkar/kubesince/internal/source"
	"github.com/gaurangomkar/kubesince/internal/subject"
)

func TestArgoAndFlux(t *testing.T) {
	at := time.Date(2026, 12, 5, 2, 14, 0, 0, time.UTC)
	app := object(map[string]any{
		"apiVersion": "argoproj.io/v1alpha1",
		"kind":       "Application",
		"metadata":   map[string]any{"name": "checkout", "namespace": "shop"},
		"spec":       map[string]any{"destination": map[string]any{"namespace": "shop"}},
		"status": map[string]any{
			"history": []any{map[string]any{
				"revision": "abcdef1234567890", "deployedAt": "2026-12-05T02:09:05Z", "id": int64(3),
			}},
			"operationState": map[string]any{
				"finishedAt": "2026-12-05T02:09:10Z",
				"operation":  map[string]any{"initiatedBy": map[string]any{"username": "alice"}},
			},
			"resources": []any{map[string]any{
				"group": "apps", "kind": "Deployment", "namespace": "shop", "name": "checkout",
			}},
		},
	})
	flux := object(map[string]any{
		"apiVersion": "kustomize.toolkit.fluxcd.io/v1",
		"kind":       "Kustomization",
		"metadata":   map[string]any{"name": "shop", "namespace": "shop"},
		"spec":       map[string]any{"targetNamespace": "shop"},
		"status": map[string]any{
			"lastAppliedRevision": "main@sha1:abc123",
			"conditions": []any{map[string]any{
				"type": "Ready", "status": "True", "lastTransitionTime": "2026-12-05T01:50:00Z",
			}},
		},
	})
	clients := kube.NewFake("shop", kube.Bundle{Dynamic: []runtime.Object{app, flux}})
	subj := &subject.Subject{Target: model.Ref{Kind: "Deployment", Namespace: "shop", Name: "checkout"}}
	ev, err := New().Collect(context.Background(), &source.Env{Clients: clients}, subj, model.NewWindow(at, 2*time.Hour, 15*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	blob := ""
	for _, e := range ev {
		blob += e.Summary + "\n"
		if e.Kind != model.KindGitOpsSync {
			t.Fatalf("kind %s", e.Kind)
		}
	}
	if !strings.Contains(blob, "synced revision abcdef123456") || !strings.Contains(blob, "by alice") {
		t.Fatalf("argo summary missing:\n%s", blob)
	}
	if !strings.Contains(blob, "kustomization shop synced") || !strings.Contains(blob, "main@sha1:abc123") {
		t.Fatalf("flux summary missing:\n%s", blob)
	}
	var approx int
	for _, e := range ev {
		if e.Confidence == model.ConfidenceApproximate {
			approx++
		}
	}
	if approx != 1 {
		t.Fatalf("want the flux condition marked approximate, events:\n%s", blob)
	}
}

func TestMissingCRDDoesNotFail(t *testing.T) {
	// A dynamic client with no objects still lists the registered kinds as empty.
	clients := kube.NewFake("shop", kube.Bundle{})
	subj := &subject.Subject{Target: model.Ref{Kind: "Deployment", Namespace: "shop", Name: "checkout"}}
	ev, err := New().Collect(context.Background(), &source.Env{Clients: clients}, subj, model.NewWindow(time.Now(), time.Hour, time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(ev) != 0 {
		t.Fatalf("got %#v", ev)
	}
}

func object(m map[string]any) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: m}
	u.SetAPIVersion(m["apiVersion"].(string))
	u.SetKind(m["kind"].(string))
	return u
}
