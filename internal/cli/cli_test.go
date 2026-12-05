package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/gaurangomkar/kubesince/internal/config"
	"github.com/gaurangomkar/kubesince/internal/kube"
)

func TestCommandsWithoutCluster(t *testing.T) {
	t.Setenv("KUBECONFIG", t.TempDir()+"/missing")
	t.Setenv("NO_COLOR", "1")

	var stdout, stderr bytes.Buffer
	if code := Execute(context.Background(), nil, &stdout, &stderr); code != 1 {
		t.Fatalf("missing target: code %d stderr %s", code, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := Execute(context.Background(), []string{"--at", "nope", "deploy/checkout"}, &stdout, &stderr); code != 1 {
		t.Fatalf("bad time: code %d stderr %s", code, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := Execute(context.Background(), []string{"deploy/checkout", "-n", "shop"}, &stdout, &stderr); code != 2 {
		t.Fatalf("no cluster: code %d stderr %s", code, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := Execute(context.Background(), []string{"rbac"}, &stdout, &stderr); code != 0 {
		t.Fatalf("rbac code %d %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "kind: ClusterRole") || !strings.Contains(stdout.String(), "kind: Role") {
		t.Fatalf("rbac output:\n%s", stdout.String())
	}
	if strings.Contains(stdout.String(), "create") || strings.Contains(stdout.String(), "\n    - watch") || strings.Contains(stdout.String(), "delete") {
		t.Fatalf("rbac should be get and list only:\n%s", stdout.String())
	}

	stdout.Reset()
	if code := Execute(context.Background(), []string{"version"}, &stdout, &stderr); code != 0 {
		t.Fatal(code)
	}
	if !strings.Contains(stdout.String(), "kubesince dev") {
		t.Fatalf("version %q", stdout.String())
	}

	stdout.Reset()
	if code := Execute(context.Background(), []string{"completion", "bash"}, &stdout, &stderr); code != 0 {
		t.Fatalf("completion %d %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "kubesince") {
		t.Fatal("completion script missing the command name")
	}

	stdout.Reset()
	stderr.Reset()
	if code := Execute(context.Background(), []string{"sources"}, &stdout, &stderr); code != 0 {
		t.Fatalf("sources code %d stderr %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "workload") || !strings.Contains(stdout.String(), "no") {
		t.Fatalf("sources stdout:\n%s\nstderr:\n%s", stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "cluster:") {
		t.Fatalf("expected a cluster note on stderr, got %q", stderr.String())
	}
}

func TestRunWithClients(t *testing.T) {
	at := time.Date(2026, 12, 5, 2, 14, 0, 0, time.UTC)
	rs := &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{
			Name: "checkout-7c9d", Namespace: "shop",
			CreationTimestamp: metav1.NewTime(time.Date(2026, 12, 5, 2, 12, 41, 0, time.UTC)),
			Annotations:       map[string]string{"deployment.kubernetes.io/revision": "14"},
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: "apps/v1", Kind: "Deployment", Name: "checkout",
			}},
		},
		Spec: appsv1.ReplicaSetSpec{Template: corev1.PodTemplateSpec{
			Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "app", Image: "ghcr.io/shop/app:1.9.0"}}},
		}},
	}
	prev := rs.DeepCopy()
	prev.Name = "checkout-6b8c"
	prev.Annotations = map[string]string{"deployment.kubernetes.io/revision": "13"}
	prev.CreationTimestamp = metav1.NewTime(at.Add(-24 * time.Hour))
	prev.Spec.Template.Spec.Containers[0].Image = "ghcr.io/shop/app:1.8.2"
	dep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: "checkout", Namespace: "shop"},
		Spec: appsv1.DeploymentSpec{
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "checkout"}},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": "checkout"}},
				Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "app", Image: "ghcr.io/shop/app:1.9.0"}}},
			},
		},
	}
	clients := kube.NewFake("shop", kube.Bundle{Typed: []runtime.Object{dep, prev, rs}})
	res, err := RunWithClients(context.Background(), Request{
		Target:    "deploy/checkout",
		Namespace: "shop",
		At:        at,
		Config:    config.Defaults(),
		Clients:   clients,
		Format:    "table",
		NoColor:   true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Output, "image app 1.8.2 -> 1.9.0") {
		t.Fatalf("output:\n%s", res.Output)
	}
	if !strings.Contains(res.Output, "Top suspects") || !strings.Contains(res.Output, "Timeline") {
		t.Fatalf("output:\n%s", res.Output)
	}
}
