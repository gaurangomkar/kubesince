package scenario

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/gaurangomkar/kubesince/internal/cli"
	"github.com/gaurangomkar/kubesince/internal/config"
	"github.com/gaurangomkar/kubesince/internal/kube"
)

const (
	cmSentinel     = "SENTINEL_CM_VALUE_9f3a"
	envSentinel    = "SENTINEL_ENV_VALUE_9f3a"
	secretSentinel = "SENTINEL_SECRET_VALUE_9f3a"
	helmSentinel   = "SENTINEL_HELM_VALUE_9f3a"
)

func TestRedaction(t *testing.T) {
	at := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	clients := redactionClients(t, at)
	cfg := config.Defaults()
	for _, format := range []string{"table", "timeline", "markdown", "json"} {
		res, err := cli.RunWithClients(context.Background(), cli.Request{
			Target: "deploy/checkout", Namespace: "shop", At: at, Config: cfg,
			Clients: clients, Format: format, NoColor: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range []string{cmSentinel, envSentinel, secretSentinel, helmSentinel} {
			if strings.Contains(res.Output, s) {
				t.Fatalf("%s leaked %s\n%s", format, s, res.Output)
			}
		}
	}

	clients = redactionClients(t, at)
	res, err := cli.RunWithClients(context.Background(), cli.Request{
		Target: "deploy/checkout", Namespace: "shop", At: at, Config: cfg,
		Clients: clients, Format: "table", NoColor: true, ShowValues: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Output, envSentinel) {
		t.Fatal("show-values should include the env value")
	}
	if !strings.Contains(res.Output, cmSentinel) {
		t.Fatal("show-values should include the configmap value")
	}
	if strings.Contains(res.Output, secretSentinel) || strings.Contains(res.Output, helmSentinel) {
		t.Fatalf("show-values leaked a secret or helm values:\n%s", res.Output)
	}
}

func redactionClients(t *testing.T, at time.Time) *kube.Clients {
	t.Helper()
	ns := "shop"
	dep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name: "checkout", Namespace: ns,
			Labels: map[string]string{"meta.helm.sh/release-name": "checkout"},
		},
		Spec: appsv1.DeploymentSpec{
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "checkout"}},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": "checkout"}},
				Spec: corev1.PodSpec{Containers: []corev1.Container{{
					Name: "app", Image: "app:2",
					Env: []corev1.EnvVar{{Name: "TOKEN", Value: envSentinel}},
					EnvFrom: []corev1.EnvFromSource{{
						ConfigMapRef: &corev1.ConfigMapEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: "checkout-env"}},
						SecretRef:    &corev1.SecretEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: "checkout-secrets"}},
					}},
				}}},
			},
		},
	}
	prev := rs("checkout-a", ns, at.Add(-3*time.Hour), 1, "app:1", "old")
	next := rs("checkout-b", ns, at.Add(-2*time.Minute), 2, "app:2", envSentinel)
	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: "checkout-env", Namespace: ns},
		Data:       map[string]string{"TOKEN": cmSentinel},
	}
	wrote := metav1.NewTime(at.Add(-5 * time.Minute))
	cmMeta := &metav1.PartialObjectMetadata{
		TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "ConfigMap"},
		ObjectMeta: metav1.ObjectMeta{
			Name: "checkout-env", Namespace: ns,
			ManagedFields: []metav1.ManagedFieldsEntry{{
				Manager: "kubectl", Operation: metav1.ManagedFieldsOperationUpdate, APIVersion: "v1",
				Time: &wrote, FieldsType: "FieldsV1",
				FieldsV1: &metav1.FieldsV1{Raw: []byte(`{"f:data":{"f:TOKEN":{}}}`)},
			}},
		},
	}
	sec := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "checkout-secrets", Namespace: ns},
		Data:       map[string][]byte{"TOKEN": []byte(secretSentinel)},
	}
	secMeta := &metav1.PartialObjectMetadata{
		TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "Secret"},
		ObjectMeta: metav1.ObjectMeta{
			Name: "checkout-secrets", Namespace: ns,
			ManagedFields: []metav1.ManagedFieldsEntry{{
				Manager: "kubectl", Operation: metav1.ManagedFieldsOperationUpdate, APIVersion: "v1",
				Time: &wrote, FieldsType: "FieldsV1",
				FieldsV1: &metav1.FieldsV1{Raw: []byte(`{"f:data":{"f:TOKEN":{}}}`)},
			}},
		},
	}
	helmSec := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name: "sh.helm.release.v1.checkout.v2", Namespace: ns,
			Labels: map[string]string{"name": "checkout", "owner": "helm"},
		},
		Type: "helm.sh/release.v1",
		Data: map[string][]byte{"release": helmPayload(t, at.Add(-4*time.Minute))},
	}
	return kube.NewFake(ns, kube.Bundle{
		Typed:    []runtime.Object{dep, prev, next, cm, sec, helmSec},
		Metadata: []runtime.Object{cmMeta, secMeta},
	})
}

func rs(name, ns string, at time.Time, rev int, image, envVal string) *appsv1.ReplicaSet {
	ctrl := true
	return &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{
			Name: name, Namespace: ns, CreationTimestamp: metav1.NewTime(at),
			Annotations: map[string]string{"deployment.kubernetes.io/revision": itoa(rev)},
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: "apps/v1", Kind: "Deployment", Name: "checkout", UID: "checkout", Controller: &ctrl,
			}},
		},
		Spec: appsv1.ReplicaSetSpec{Template: corev1.PodTemplateSpec{
			ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"pod-template-hash": name}},
			Spec: corev1.PodSpec{Containers: []corev1.Container{{
				Name: "app", Image: image,
				Env: []corev1.EnvVar{{Name: "TOKEN", Value: envVal}},
			}}},
		}},
	}
}

func helmPayload(t *testing.T, deployed time.Time) []byte {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"name": "checkout", "version": 2,
		"info":     map[string]any{"status": "deployed", "last_deployed": deployed.UTC().Format(time.RFC3339)},
		"chart":    map[string]any{"metadata": map[string]any{"name": "checkout", "version": "1.0.0", "appVersion": "2"}},
		"values":   map[string]any{"token": helmSentinel},
		"manifest": helmSentinel,
	})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return []byte(base64.StdEncoding.EncodeToString(buf.Bytes()))
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [4]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
