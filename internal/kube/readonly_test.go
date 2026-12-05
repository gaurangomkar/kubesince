package kube

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

func TestGuardBlocksWritesAndWatches(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Method + " " + r.URL.RequestURI()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	g := guard{base: srv.Client().Transport}
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/namespaces/shop/configmaps", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.RoundTrip(req); err == nil {
		t.Fatal("POST should be refused")
	}

	req, err = http.NewRequest(http.MethodGet, srv.URL+"/api/v1/pods?watch=true", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.RoundTrip(req); err == nil {
		t.Fatal("watch should be refused")
	}

	req, err = http.NewRequest(http.MethodGet, srv.URL+"/api/v1/pods", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := g.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := res.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if got != "GET /api/v1/pods" {
		t.Fatalf("upstream saw %q", got)
	}
}

func TestFakeClientsRoundTrip(t *testing.T) {
	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: "checkout-env", Namespace: "shop"},
		Data:       map[string]string{"PAYMENTS_URL": "https://secret.example"},
	}
	partial := &metav1.PartialObjectMetadata{
		TypeMeta:   metav1.TypeMeta{APIVersion: "v1", Kind: "ConfigMap"},
		ObjectMeta: metav1.ObjectMeta{Name: "checkout-env", Namespace: "shop"},
	}
	c := NewFake("shop", Bundle{
		Typed:    []runtime.Object{cm},
		Metadata: []runtime.Object{partial},
	})
	got, err := c.Typed.CoreV1().ConfigMaps("shop").Get(context.Background(), "checkout-env", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Data["PAYMENTS_URL"] == "" {
		t.Fatal("typed client should see configmap data; sources that must not see it use the metadata client")
	}
	md, err := c.Metadata.Resource(schema.GroupVersionResource{Version: "v1", Resource: "configmaps"}).
		Namespace("shop").Get(context.Background(), "checkout-env", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if md.GetName() != "checkout-env" {
		t.Fatalf("metadata name %q", md.GetName())
	}
}
