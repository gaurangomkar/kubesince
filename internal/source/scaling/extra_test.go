package scaling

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

func TestAvailableAndCustomTaint(t *testing.T) {
	ok, why := New().Available(context.Background(), &source.Env{})
	if ok || why == "" {
		t.Fatalf("%v %q", ok, why)
	}
	at := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	added := metav1.NewTime(at.Add(-10 * time.Minute))
	node := &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: "node-a", CreationTimestamp: metav1.NewTime(at.Add(-48 * time.Hour))},
		Spec: corev1.NodeSpec{Taints: []corev1.Taint{{
			Key: "dedicated", Value: "shop", Effect: corev1.TaintEffectNoSchedule, TimeAdded: &added,
		}}},
	}
	clients := kube.NewFake("shop", kube.Bundle{Typed: []runtime.Object{node}})
	ok, why = New().Available(context.Background(), &source.Env{Clients: clients})
	if !ok || why != "" {
		t.Fatalf("%v %q", ok, why)
	}
	subj := &subject.Subject{Nodes: []string{"node-a", "missing"}}
	got, err := New().Collect(context.Background(), &source.Env{Clients: clients}, subj, model.NewWindow(at, time.Hour, time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Summary != "node node-a tainted dedicated=shop:NoSchedule" {
		t.Fatalf("%#v", got)
	}
}
