package fieldmgr

import (
	"context"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/gaurangomkar/kubesince/internal/kube"
	"github.com/gaurangomkar/kubesince/internal/model"
	"github.com/gaurangomkar/kubesince/internal/source"
	"github.com/gaurangomkar/kubesince/internal/subject"
)

func TestFieldPaths(t *testing.T) {
	raw := []byte(`{"f:data":{"f:PAYMENTS_URL":{},"f:LOG_LEVEL":{}},"f:status":{"f:phase":{}}}`)
	got := fieldPaths(raw)
	want := []string{"data.LOG_LEVEL", "data.PAYMENTS_URL", "status.phase"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("got %v", got)
	}
	if keys := dataKeys(withoutStatus(got)); strings.Join(keys, ",") != "LOG_LEVEL,PAYMENTS_URL" {
		t.Fatalf("keys %v", keys)
	}
}

func TestLastWriterHidesValues(t *testing.T) {
	at := time.Date(2026, 12, 5, 2, 14, 0, 0, time.UTC)
	wrote := time.Date(2026, 12, 5, 2, 9, 10, 0, time.UTC)
	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: "checkout-env", Namespace: "shop"},
		Data:       map[string]string{"PAYMENTS_URL": "SENTINEL_CM_VALUE"},
	}
	partial := partialCM("checkout-env", "shop", "argocd-controller", wrote, `{"f:data":{"f:PAYMENTS_URL":{}}}`)
	statusOnly := partialCM("checkout-env", "shop", "kube-controller-manager", wrote, `{"f:status":{"f:phase":{}}}`)
	// two entries on one object
	partial.ManagedFields = append(partial.ManagedFields, statusOnly.ManagedFields...)

	secretPartial := &metav1.PartialObjectMetadata{
		TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "Secret"},
		ObjectMeta: metav1.ObjectMeta{
			Name: "checkout-secrets", Namespace: "shop",
			ManagedFields: []metav1.ManagedFieldsEntry{{
				Manager: "argocd-controller", Operation: metav1.ManagedFieldsOperationUpdate,
				APIVersion: "v1", Time: timePtr(wrote), FieldsType: "FieldsV1",
				FieldsV1: &metav1.FieldsV1{Raw: []byte(`{"f:data":{"f:TOKEN":{}}}`)},
			}},
		},
	}
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "checkout-secrets", Namespace: "shop"},
		Data:       map[string][]byte{"TOKEN": []byte("SENTINEL_SECRET_VALUE")},
	}
	clients := kube.NewFake("shop", kube.Bundle{
		Typed:    []runtime.Object{cm, secret},
		Metadata: []runtime.Object{partial, secretPartial},
	})
	subj := &subject.Subject{
		Target:     model.Ref{Kind: "Deployment", Namespace: "shop", Name: "checkout"},
		ConfigMaps: []model.Ref{{Kind: "ConfigMap", Namespace: "shop", Name: "checkout-env"}},
		Secrets:    []model.Ref{{Kind: "Secret", Namespace: "shop", Name: "checkout-secrets"}},
	}
	ev, err := New().Collect(context.Background(), &source.Env{Clients: clients}, subj, model.NewWindow(at, 2*time.Hour, 15*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	blob := render(ev)
	if strings.Contains(blob, "SENTINEL_CM_VALUE") || strings.Contains(blob, "SENTINEL_SECRET_VALUE") {
		t.Fatalf("value leaked:\n%s", blob)
	}
	if !strings.Contains(blob, "written by argocd-controller (key PAYMENTS_URL)") {
		t.Fatalf("missing configmap line:\n%s", blob)
	}
	if !strings.Contains(blob, "key TOKEN") {
		t.Fatalf("missing secret key:\n%s", blob)
	}
	if strings.Contains(blob, "kube-controller-manager") {
		t.Fatalf("status-only manager should be skipped:\n%s", blob)
	}
	for _, e := range ev {
		if e.Confidence != model.ConfidenceLastWriter {
			t.Fatalf("confidence %s", e.Confidence)
		}
	}

	ev, err = New().Collect(context.Background(), &source.Env{Clients: clients, ShowValues: true}, subj, model.NewWindow(at, 2*time.Hour, 15*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	blob = render(ev)
	if !strings.Contains(blob, "SENTINEL_CM_VALUE") {
		t.Fatal("show-values should include the configmap value")
	}
	if strings.Contains(blob, "SENTINEL_SECRET_VALUE") {
		t.Fatal("show-values must not include secret data")
	}
}

func TestOutsideWindow(t *testing.T) {
	at := time.Date(2026, 12, 5, 2, 14, 0, 0, time.UTC)
	partial := partialCM("checkout-env", "shop", "kubectl", at.Add(-48*time.Hour), `{"f:data":{"f:A":{}}}`)
	clients := kube.NewFake("shop", kube.Bundle{Metadata: []runtime.Object{partial}})
	subj := &subject.Subject{
		Target:     model.Ref{Kind: "Deployment", Namespace: "shop", Name: "checkout"},
		ConfigMaps: []model.Ref{{Kind: "ConfigMap", Namespace: "shop", Name: "checkout-env"}},
	}
	ev, err := New().Collect(context.Background(), &source.Env{Clients: clients}, subj, model.NewWindow(at, 2*time.Hour, time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(ev) != 0 {
		t.Fatalf("got %#v", ev)
	}
}

func partialCM(name, ns, manager string, at time.Time, fields string) *metav1.PartialObjectMetadata {
	return &metav1.PartialObjectMetadata{
		TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "ConfigMap"},
		ObjectMeta: metav1.ObjectMeta{
			Name: name, Namespace: ns,
			ManagedFields: []metav1.ManagedFieldsEntry{{
				Manager: manager, Operation: metav1.ManagedFieldsOperationUpdate,
				APIVersion: "v1", Time: timePtr(at), FieldsType: "FieldsV1",
				FieldsV1: &metav1.FieldsV1{Raw: []byte(fields)},
			}},
		},
	}
}

func timePtr(t time.Time) *metav1.Time {
	tm := metav1.NewTime(t)
	return &tm
}

func render(ev []model.Event) string {
	var b strings.Builder
	for _, e := range ev {
		b.WriteString(e.Summary)
		b.WriteString("\n")
		b.WriteString(e.Headline)
		b.WriteString("\n")
	}
	return b.String()
}
