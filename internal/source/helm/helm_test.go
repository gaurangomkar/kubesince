package helm

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"reflect"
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

func TestReleaseStructHasNoValues(t *testing.T) {
	assertNoSecretFields(t, reflect.TypeOf(releaseDoc{}), "")
}

func assertNoSecretFields(t *testing.T, typ reflect.Type, path string) {
	t.Helper()
	if typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if typ.Kind() != reflect.Struct {
		return
	}
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		name := strings.ToLower(f.Name)
		tag := strings.ToLower(strings.Split(f.Tag.Get("json"), ",")[0])
		for _, bad := range []string{"values", "manifest", "config", "secretvalues"} {
			if name == bad || tag == bad {
				t.Fatalf("%s%s keeps %s", path, f.Name, bad)
			}
		}
		ft := f.Type
		if ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}
		if ft.Kind() == reflect.Struct && ft.PkgPath() != "time" {
			assertNoSecretFields(t, ft, path+f.Name+".")
		}
	}
}

func TestDecodeDropsValues(t *testing.T) {
	doc, err := decodeRelease(encodeRelease(map[string]any{
		"name": "checkout", "version": 4,
		"info": map[string]any{
			"status": "deployed", "last_deployed": "2026-12-05T02:00:00Z",
			"description": "Upgrade complete SENTINEL_HELM_VALUE",
		},
		"chart": map[string]any{"metadata": map[string]any{
			"name": "checkout", "version": "1.4.0", "appVersion": "2.0.0",
		}},
		"values":   map[string]any{"token": "SENTINEL_HELM_VALUE"},
		"manifest": "SENTINEL_HELM_VALUE",
		"config":   map[string]any{"x": "SENTINEL_HELM_VALUE"},
	}))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(doc)
	if strings.Contains(string(raw), "SENTINEL") {
		t.Fatalf("sentinel kept in %+v", doc)
	}
	if doc.Version != 4 || doc.Chart.Metadata.AppVersion != "2.0.0" || doc.Info.Status != "deployed" {
		t.Fatalf("%+v", doc)
	}
}

func TestCollect(t *testing.T) {
	at := time.Date(2026, 12, 5, 2, 14, 0, 0, time.UTC)
	body := encodeRelease(map[string]any{
		"name": "checkout", "version": 4, "namespace": "shop",
		"info": map[string]any{"status": "deployed", "last_deployed": "2026-12-05T02:04:00Z"},
		"chart": map[string]any{"metadata": map[string]any{
			"name": "checkout", "version": "1.4.0", "appVersion": "2.0.0",
		}},
		"values": map[string]any{"db": "SENTINEL_HELM_VALUE"},
	})
	sec := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name: "sh.helm.release.v1.checkout.v4", Namespace: "shop",
			Labels: map[string]string{"name": "checkout", "owner": "helm"},
		},
		Type: "helm.sh/release.v1",
		Data: map[string][]byte{"release": body},
	}
	other := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "not-helm", Namespace: "shop"},
		Data:       map[string][]byte{"release": []byte("SENTINEL_HELM_VALUE")},
	}
	clients := kube.NewFake("shop", kube.Bundle{Typed: []runtime.Object{sec, other}})
	subj := &subject.Subject{
		Target: model.Ref{Kind: "Deployment", Namespace: "shop", Name: "checkout"},
		Labels: map[string]string{"meta.helm.sh/release-name": "checkout"},
	}
	ev, err := New().Collect(context.Background(), &source.Env{Clients: clients}, subj, model.NewWindow(at, 2*time.Hour, 15*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(ev) != 1 {
		t.Fatalf("got %#v", ev)
	}
	if strings.Contains(ev[0].Summary+ev[0].Headline, "SENTINEL") {
		t.Fatalf("leaked: %#v", ev[0])
	}
	for _, v := range ev[0].Details {
		if strings.Contains(v, "SENTINEL") {
			t.Fatalf("details leaked: %#v", ev[0].Details)
		}
	}
	if !strings.Contains(ev[0].Summary, "chart checkout-1.4.0") || !strings.Contains(ev[0].Summary, "app 2.0.0") {
		t.Fatalf("summary %q", ev[0].Summary)
	}
	if ev[0].Kind != model.KindHelmRelease || ev[0].Relation != model.RelationTarget {
		t.Fatalf("kind %s rel %s", ev[0].Kind, ev[0].Relation)
	}
}

func encodeRelease(body map[string]any) []byte {
	raw, err := json.Marshal(body)
	if err != nil {
		panic(err)
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(raw); err != nil {
		panic(err)
	}
	if err := zw.Close(); err != nil {
		panic(err)
	}
	return []byte(base64.StdEncoding.EncodeToString(buf.Bytes()))
}
