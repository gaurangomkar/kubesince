package subject

import (
	"context"
	"errors"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/gaurangomkar/kubesince/internal/kube"
	"github.com/gaurangomkar/kubesince/internal/model"
)

func TestParseTarget(t *testing.T) {
	tests := []struct {
		in      string
		kind    string
		name    string
		wantErr bool
	}{
		{in: "deploy/checkout", kind: "Deployment", name: "checkout"},
		{in: "deployment/checkout", kind: "Deployment", name: "checkout"},
		{in: "sts/db", kind: "StatefulSet", name: "db"},
		{in: "statefulset/db", kind: "StatefulSet", name: "db"},
		{in: "ds/agent", kind: "DaemonSet", name: "agent"},
		{in: "daemonset/agent", kind: "DaemonSet", name: "agent"},
		{in: "checkout", kind: "", name: "checkout"},
		{in: "a/b/c", wantErr: true},
		{in: "foo/bar", wantErr: true},
		{in: "", wantErr: true},
		{in: "deploy/", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := ParseTarget(tt.in)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Kind != tt.kind || got.Name != tt.name {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestResolveDeploymentDependencies(t *testing.T) {
	ns := "shop"
	dep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "checkout",
			Namespace: ns,
			Labels:    map[string]string{"app.kubernetes.io/instance": "checkout"},
		},
		Spec: appsv1.DeploymentSpec{
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "checkout"}},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": "checkout"}},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{{
						Name:  "app",
						Image: "ghcr.io/shop/app:1.9.0",
						Env: []corev1.EnvVar{{
							Name: "PAYMENTS_URL",
							ValueFrom: &corev1.EnvVarSource{
								ConfigMapKeyRef: &corev1.ConfigMapKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: "checkout-env"}, Key: "PAYMENTS_URL"},
							},
						}},
						EnvFrom: []corev1.EnvFromSource{{
							SecretRef: &corev1.SecretEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: "checkout-secrets"}},
						}},
					}},
					Volumes: []corev1.Volume{
						{Name: "data", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "checkout-data"}}},
						{Name: "extra", VolumeSource: corev1.VolumeSource{Projected: &corev1.ProjectedVolumeSource{Sources: []corev1.VolumeProjection{
							{ConfigMap: &corev1.ConfigMapProjection{LocalObjectReference: corev1.LocalObjectReference{Name: "checkout-extra"}}},
						}}}},
					},
				},
			},
		},
	}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "checkout-abc", Namespace: ns, Labels: map[string]string{"app": "checkout"}},
		Spec:       corev1.PodSpec{NodeName: "node-a", Containers: []corev1.Container{{Name: "app", Image: "ghcr.io/shop/app:1.9.0"}}},
	}
	otherPod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "other", Namespace: ns, Labels: map[string]string{"app": "other"}},
		Spec:       corev1.PodSpec{NodeName: "node-z"},
	}
	svc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{Name: "checkout", Namespace: ns},
		Spec:       corev1.ServiceSpec{Selector: map[string]string{"app": "checkout"}},
	}
	otherSvc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{Name: "other", Namespace: ns},
		Spec:       corev1.ServiceSpec{Selector: map[string]string{"app": "other"}},
	}
	emptySvc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{Name: "headless-none", Namespace: ns},
	}
	hpa := &autoscalingv2.HorizontalPodAutoscaler{
		ObjectMeta: metav1.ObjectMeta{Name: "checkout", Namespace: ns},
		Spec: autoscalingv2.HorizontalPodAutoscalerSpec{
			ScaleTargetRef: autoscalingv2.CrossVersionObjectReference{Kind: "Deployment", Name: "checkout", APIVersion: "apps/v1"},
		},
	}
	otherHPA := &autoscalingv2.HorizontalPodAutoscaler{
		ObjectMeta: metav1.ObjectMeta{Name: "other", Namespace: ns},
		Spec: autoscalingv2.HorizontalPodAutoscalerSpec{
			ScaleTargetRef: autoscalingv2.CrossVersionObjectReference{Kind: "Deployment", Name: "other"},
		},
	}
	ing := &networkingv1.Ingress{
		ObjectMeta: metav1.ObjectMeta{Name: "checkout", Namespace: ns},
		Spec: networkingv1.IngressSpec{
			Rules: []networkingv1.IngressRule{{
				IngressRuleValue: networkingv1.IngressRuleValue{HTTP: &networkingv1.HTTPIngressRuleValue{
					Paths: []networkingv1.HTTPIngressPath{{
						Backend: networkingv1.IngressBackend{Service: &networkingv1.IngressServiceBackend{Name: "checkout", Port: networkingv1.ServiceBackendPort{Number: 80}}},
					}},
				}},
			}},
		},
	}
	clients := kube.NewFake(ns, kube.Bundle{Typed: []runtime.Object{dep, pod, otherPod, svc, otherSvc, emptySvc, hpa, otherHPA, ing}})

	s, err := Resolve(context.Background(), clients, ns, Target{Kind: "Deployment", Name: "checkout"})
	if err != nil {
		t.Fatal(err)
	}
	if s.Target.String() != "deployment/shop/checkout" {
		t.Fatalf("target %s", s.Target)
	}
	if s.HelmReleaseName() != "checkout" {
		t.Fatalf("helm release %q", s.HelmReleaseName())
	}
	if len(s.Images) != 1 || s.Images[0] != "ghcr.io/shop/app:1.9.0" {
		t.Fatalf("images %#v", s.Images)
	}
	assertNames(t, "configmaps", s.ConfigMaps, "checkout-env", "checkout-extra")
	assertNames(t, "secrets", s.Secrets, "checkout-secrets")
	assertNames(t, "pvcs", s.PVCs, "checkout-data")
	assertNames(t, "services", s.Services, "checkout")
	assertNames(t, "hpas", s.HPAs, "checkout")
	assertNames(t, "ingresses", s.Ingresses, "checkout")
	if len(s.Pods) != 1 || s.Pods[0].Name != "checkout-abc" {
		t.Fatalf("pods %#v", s.Pods)
	}
	if len(s.Nodes) != 1 || s.Nodes[0] != "node-a" {
		t.Fatalf("nodes %#v", s.Nodes)
	}
	if s.Relation("Pod", ns, "checkout-abc") != model.RelationTarget {
		t.Fatal("pod should be the target")
	}
	if s.Relation("ConfigMap", ns, "checkout-env") != model.RelationDependency {
		t.Fatal("configmap should be a dependency")
	}
	if s.Relation("ConfigMap", ns, "unrelated") != model.RelationSameNamespace {
		t.Fatal("same-namespace object")
	}
	if s.Relation("Node", "", "node-a") != model.RelationDependency {
		t.Fatal("node should be a dependency")
	}
}

func TestResolveBareNameFallsThrough(t *testing.T) {
	ns := "shop"
	sts := &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{Name: "db", Namespace: ns},
		Spec: appsv1.StatefulSetSpec{
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "db"}},
			Template: corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": "db"}}},
		},
	}
	clients := kube.NewFake(ns, kube.Bundle{Typed: []runtime.Object{sts}})
	s, err := Resolve(context.Background(), clients, ns, Target{Name: "db"})
	if err != nil {
		t.Fatal(err)
	}
	if s.Target.Kind != "StatefulSet" {
		t.Fatalf("kind %s", s.Target.Kind)
	}
	_, err = Resolve(context.Background(), clients, ns, Target{Kind: "Deployment", Name: "db"})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("explicit deploy should not fall through, err=%v", err)
	}
}

func TestResolveMissing(t *testing.T) {
	clients := kube.NewFake("shop", kube.Bundle{})
	_, err := Resolve(context.Background(), clients, "shop", Target{Name: "nope"})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err %v", err)
	}
}

func assertNames(t *testing.T, what string, refs []model.Ref, want ...string) {
	t.Helper()
	if len(refs) != len(want) {
		t.Fatalf("%s: got %#v want %v", what, refs, want)
	}
	for i, w := range want {
		if refs[i].Name != w {
			t.Fatalf("%s[%d] = %s, want %s", what, i, refs[i].Name, w)
		}
	}
}
