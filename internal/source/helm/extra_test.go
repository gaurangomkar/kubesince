package helm

import (
	"context"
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

func TestAvailableAndBadSecret(t *testing.T) {
	ok, why := New().Available(context.Background(), &source.Env{})
	if ok || why == "" {
		t.Fatalf("%v %q", ok, why)
	}
	bad := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name: "sh.helm.release.v1.checkout.v1", Namespace: "shop",
			Labels: map[string]string{"name": "checkout", "owner": "helm"},
		},
		Type: "helm.sh/release.v1",
		Data: map[string][]byte{"release": []byte("not-a-release")},
	}
	clients := kube.NewFake("shop", kube.Bundle{Typed: []runtime.Object{bad}})
	ok, why = New().Available(context.Background(), &source.Env{Clients: clients})
	if !ok || why != "" {
		t.Fatalf("%v %q", ok, why)
	}
	subj := &subject.Subject{
		Target: model.Ref{Kind: "Deployment", Namespace: "shop", Name: "checkout"},
		Labels: map[string]string{"app.kubernetes.io/instance": "checkout"},
	}
	env := &source.Env{Clients: clients}
	ev, err := New().Collect(context.Background(), env, subj, model.NewWindow(time.Now(), time.Hour, time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(ev) != 0 || len(env.Warnings()) == 0 {
		t.Fatalf("events %#v warnings %v", ev, env.Warnings())
	}
	none := &subject.Subject{Target: model.Ref{Kind: "Deployment", Namespace: "shop", Name: "checkout"}}
	ev, err = New().Collect(context.Background(), env, none, model.NewWindow(time.Now(), time.Hour, time.Minute))
	if err != nil || len(ev) != 0 {
		t.Fatalf("err %v events %#v", err, ev)
	}
}
