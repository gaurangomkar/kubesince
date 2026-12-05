package workload

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"

	"github.com/gaurangomkar/kubesince/internal/kube"
	"github.com/gaurangomkar/kubesince/internal/model"
	"github.com/gaurangomkar/kubesince/internal/source"
	"github.com/gaurangomkar/kubesince/internal/subject"
)

func TestImageChange(t *testing.T) {
	at := time.Date(2026, 12, 5, 2, 14, 0, 0, time.UTC)
	oldAt := at.Add(-24 * time.Hour)
	newAt := time.Date(2026, 12, 5, 2, 12, 41, 0, time.UTC)
	clients := kube.NewFake("shop", kube.Bundle{Typed: []runtime.Object{
		rs("checkout-6b8c", "shop", "checkout", 13, oldAt, "ghcr.io/shop/app:1.8.2", "", map[string]string{"PAYMENTS_URL": "https://old.example"}),
		rs("checkout-7c9d", "shop", "checkout", 14, newAt, "ghcr.io/shop/app:1.9.0", "", map[string]string{"PAYMENTS_URL": "SENTINEL_ENV_VALUE"}),
	}})
	subj := &subject.Subject{Target: model.Ref{Kind: "Deployment", Namespace: "shop", Name: "checkout"}}
	ev, err := New().Collect(context.Background(), &source.Env{Clients: clients}, subj, model.NewWindow(at, 2*time.Hour, 15*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(ev) != 1 {
		t.Fatalf("events: %#v", ev)
	}
	if ev[0].Kind != model.KindImageChange {
		t.Fatalf("kind %s", ev[0].Kind)
	}
	want := "image app 1.8.2 -> 1.9.0, env PAYMENTS_URL changed, revision 14"
	if ev[0].Summary != want {
		t.Fatalf("summary %q", ev[0].Summary)
	}
	if strings.Contains(ev[0].Summary, "SENTINEL_ENV_VALUE") || strings.Contains(ev[0].Headline, "SENTINEL_ENV_VALUE") || strings.Contains(ev[0].Summary, "https://old.example") {
		t.Fatalf("env value leaked: %#v", ev[0])
	}
	if ev[0].Headline != "image app 1.8.2 -> 1.9.0, env PAYMENTS_URL changed (ReplicaSet checkout-7c9d, revision 14)" {
		t.Fatalf("headline %q", ev[0].Headline)
	}
	if ev[0].Detail("revision") != "14" || ev[0].Detail("prev_revision") != "13" {
		t.Fatalf("details %#v", ev[0].Details)
	}
	if !ev[0].Time.Equal(newAt) {
		t.Fatalf("time %s", ev[0].Time)
	}
}

func TestRestartOnly(t *testing.T) {
	at := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	clients := kube.NewFake("shop", kube.Bundle{Typed: []runtime.Object{
		rs("checkout-aaa1", "shop", "checkout", 1, at.Add(-3*time.Hour), "ghcr.io/shop/app:1.0.0", "", nil),
		rs("checkout-bbb2", "shop", "checkout", 2, at.Add(-2*time.Minute), "ghcr.io/shop/app:1.0.0", "2026-12-05T11:58:00Z", nil),
	}})
	subj := &subject.Subject{Target: model.Ref{Kind: "Deployment", Namespace: "shop", Name: "checkout"}}
	ev, err := New().Collect(context.Background(), &source.Env{Clients: clients}, subj, model.NewWindow(at, 2*time.Hour, 15*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(ev) != 1 {
		t.Fatalf("got %d events", len(ev))
	}
	if ev[0].Kind != model.KindRollout {
		t.Fatalf("kind %s", ev[0].Kind)
	}
	if ev[0].Detail("changes") != "pod-template-hash,kubectl.kubernetes.io/restartedAt" {
		t.Fatalf("changes %q", ev[0].Detail("changes"))
	}
	if ev[0].Summary != "restarted (rollout restart), revision 2" {
		t.Fatalf("summary %q", ev[0].Summary)
	}
}

func TestShowValues(t *testing.T) {
	at := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	prev := rs("checkout-aaa1", "shop", "checkout", 1, at.Add(-3*time.Hour), "app:1", "", map[string]string{"FOO": "old"})
	next := rs("checkout-bbb2", "shop", "checkout", 2, at.Add(-time.Minute), "app:1", "", map[string]string{"FOO": "new-value"})
	clients := kube.NewFake("shop", kube.Bundle{Typed: []runtime.Object{prev, next}})
	subj := &subject.Subject{Target: model.Ref{Kind: "Deployment", Namespace: "shop", Name: "checkout"}}
	ev, err := New().Collect(context.Background(), &source.Env{Clients: clients, ShowValues: true}, subj, model.NewWindow(at, 2*time.Hour, time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(ev) != 1 {
		t.Fatalf("got %#v", ev)
	}
	if !strings.Contains(ev[0].Summary, `"old" -> "new-value"`) {
		t.Fatalf("summary %q", ev[0].Summary)
	}
}

func TestControllerRevision(t *testing.T) {
	at := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	clients := kube.NewFake("shop", kube.Bundle{Typed: []runtime.Object{
		cr("db-1", "shop", "StatefulSet", "db", 1, at.Add(-3*time.Hour), "db:1"),
		cr("db-2", "shop", "StatefulSet", "db", 2, at.Add(-10*time.Minute), "db:2"),
	}})
	subj := &subject.Subject{Target: model.Ref{Kind: "StatefulSet", Namespace: "shop", Name: "db"}}
	ev, err := New().Collect(context.Background(), &source.Env{Clients: clients}, subj, model.NewWindow(at, 2*time.Hour, time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(ev) != 1 {
		t.Fatalf("got %#v", ev)
	}
	if ev[0].Kind != model.KindImageChange {
		t.Fatalf("kind %s summary %s", ev[0].Kind, ev[0].Summary)
	}
	if !strings.Contains(ev[0].Summary, "1 -> 2") {
		t.Fatalf("summary %q", ev[0].Summary)
	}
}

func TestAvailable(t *testing.T) {
	ok, why := New().Available(context.Background(), &source.Env{})
	if ok || why == "" {
		t.Fatalf("ok %v why %q", ok, why)
	}
	clients := kube.NewFake("shop", kube.Bundle{})
	ok, why = New().Available(context.Background(), &source.Env{Clients: clients})
	if !ok || why != "" {
		t.Fatalf("ok %v why %q", ok, why)
	}
}

func TestResourceAndProbeDiff(t *testing.T) {
	prev := corev1.PodTemplateSpec{Spec: corev1.PodSpec{Containers: []corev1.Container{{
		Name: "app", Image: "app:1",
		Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{
			corev1.ResourceCPU: resource.MustParse("100m"),
		}},
		LivenessProbe: &corev1.Probe{TimeoutSeconds: 1},
	}}}}
	next := prev.DeepCopy()
	next.Spec.Containers[0].Resources.Requests[corev1.ResourceCPU] = resource.MustParse("200m")
	next.Spec.Containers[0].LivenessProbe = &corev1.Probe{TimeoutSeconds: 5}
	d := diffTemplates(&prev, *next, false)
	if !hasKey(d.Changes(), "resources") || !hasKey(d.Changes(), "probes") {
		t.Fatalf("changes %s text %s", d.Changes(), d.Text())
	}
	if !strings.Contains(d.Text(), "100m -> 200m") || !strings.Contains(d.Text(), "liveness probe app changed") {
		t.Fatalf("text %s", d.Text())
	}
}

func rs(name, ns, owner string, rev int, at time.Time, image, restarted string, env map[string]string) *appsv1.ReplicaSet {
	var envs []corev1.EnvVar
	for k, v := range env {
		envs = append(envs, corev1.EnvVar{Name: k, Value: v})
	}
	lbl := map[string]string{"app": owner, "pod-template-hash": name[len(name)-4:]}
	ann := map[string]string{}
	if restarted != "" {
		ann[restartAnno] = restarted
	}
	ctrl := true
	return &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:              name,
			Namespace:         ns,
			CreationTimestamp: metav1.NewTime(at),
			Annotations:       map[string]string{revisionAnnotation: strconv.Itoa(rev)},
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: "apps/v1", Kind: "Deployment", Name: owner, UID: types.UID(owner), Controller: &ctrl,
			}},
		},
		Spec: appsv1.ReplicaSetSpec{
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: lbl, Annotations: ann},
				Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "app", Image: image, Env: envs}}},
			},
		},
	}
}

func cr(name, ns, kind, owner string, rev int64, at time.Time, image string) *appsv1.ControllerRevision {
	raw, err := json.Marshal(map[string]any{
		"spec": map[string]any{
			"template": corev1.PodTemplateSpec{
				Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "app", Image: image}}},
			},
		},
	})
	if err != nil {
		panic(err)
	}
	ctrl := true
	return &appsv1.ControllerRevision{
		ObjectMeta: metav1.ObjectMeta{
			Name:              name,
			Namespace:         ns,
			CreationTimestamp: metav1.NewTime(at),
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: "apps/v1", Kind: kind, Name: owner, UID: types.UID(owner), Controller: &ctrl,
			}},
		},
		Revision: rev,
		Data:     runtime.RawExtension{Raw: raw},
	}
}
