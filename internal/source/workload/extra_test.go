package workload

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

func TestCreatedCommandAndRefs(t *testing.T) {
	created := diffTemplates(nil, corev1.PodTemplateSpec{Spec: corev1.PodSpec{Containers: []corev1.Container{{
		Name: "app", Image: "ghcr.io/shop/app:1.0.0",
	}}}}, false)
	if !hasKey(created.Changes(), "created") || !hasKey(created.Changes(), "image") {
		t.Fatalf("created %#v", created)
	}
	prev := corev1.PodTemplateSpec{Spec: corev1.PodSpec{Containers: []corev1.Container{{
		Name: "app", Image: "app:1", Command: []string{"run"}, Args: []string{"--a"},
		EnvFrom: []corev1.EnvFromSource{{ConfigMapRef: &corev1.ConfigMapEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: "old"}}}},
	}}}}
	next := prev.DeepCopy()
	next.Spec.Containers[0].Command = []string{"serve"}
	next.Spec.Containers[0].Args = []string{"--b"}
	next.Spec.Containers[0].EnvFrom = []corev1.EnvFromSource{{ConfigMapRef: &corev1.ConfigMapEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: "new"}}}}
	next.Spec.Volumes = []corev1.Volume{{Name: "data", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "data"}}}}
	d := diffTemplates(&prev, *next, true)
	if !hasKey(d.Changes(), "command") || !hasKey(d.Changes(), "args") || !hasKey(d.Changes(), "configmap") || !hasKey(d.Changes(), "pvc") {
		t.Fatalf("changes %s text %s", d.Changes(), d.Text())
	}
	if !containsStr(d.Text(), "serve") {
		t.Fatalf("show-values command missing: %s", d.Text())
	}
	other := diffTemplates(&prev, corev1.PodTemplateSpec{Spec: corev1.PodSpec{Containers: []corev1.Container{{
		Name: "app", Image: "example.com:5000/app:2",
		Resources: corev1.ResourceRequirements{Limits: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("64Mi")}},
	}}}}, false)
	if other.Text() == "" {
		t.Fatal("expected a diff")
	}
}

func containsStr(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && (s == sub || len(s) > 0 && index(s, sub) >= 0))
}

func index(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
