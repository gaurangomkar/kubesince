package scaling

import (
	"context"
	"testing"
	"time"

	autoscalingv2 "k8s.io/api/autoscaling/v2"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/gaurangomkar/kubesince/internal/kube"
	"github.com/gaurangomkar/kubesince/internal/model"
	"github.com/gaurangomkar/kubesince/internal/source"
	"github.com/gaurangomkar/kubesince/internal/subject"
)

func TestScaleMessage(t *testing.T) {
	cases := []struct {
		msg  string
		want string
	}{
		{msg: "New size: 3; old size: 6; reason: All metrics below target", want: "scaled 6 -> 3"},
		{msg: "New size: 3; reason: cpu below target", want: "scaled to 3"},
		{msg: "scaled from 6 to 3", want: "scaled 6 -> 3"},
	}
	for _, tt := range cases {
		if got := scaleSummary(tt.msg, 0); got != tt.want {
			t.Errorf("scaleSummary(%q) = %q, want %q", tt.msg, got, tt.want)
		}
	}
}

func TestHPAAndNode(t *testing.T) {
	at := time.Date(2026, 12, 5, 2, 14, 0, 0, time.UTC)
	scaleAt := time.Date(2026, 12, 5, 1, 58, 33, 0, time.UTC)
	nodeAt := at.Add(-20 * time.Minute)
	cordonAt := at.Add(-25 * time.Minute)
	ev := &corev1.Event{
		ObjectMeta: metav1.ObjectMeta{Name: "hpa", Namespace: "shop"},
		InvolvedObject: corev1.ObjectReference{
			Kind: "HorizontalPodAutoscaler", Namespace: "shop", Name: "checkout",
		},
		Reason:        "SuccessfulRescale",
		Message:       "New size: 3; old size: 6; reason: All metrics below target",
		Type:          corev1.EventTypeNormal,
		LastTimestamp: metav1.NewTime(scaleAt),
	}
	joined := metav1.NewTime(nodeAt)
	cordon := metav1.NewTime(cordonAt)
	nodeB := &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: "node-b", CreationTimestamp: joined},
	}
	nodeA := &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: "node-a", CreationTimestamp: metav1.NewTime(at.Add(-48 * time.Hour))},
		Spec: corev1.NodeSpec{Taints: []corev1.Taint{{
			Key: corev1.TaintNodeUnschedulable, Effect: corev1.TaintEffectNoSchedule, TimeAdded: &cordon,
		}}},
	}
	clients := kube.NewFake("shop", kube.Bundle{Typed: []runtime.Object{ev, nodeA, nodeB}})
	subj := &subject.Subject{
		Target: model.Ref{Kind: "Deployment", Namespace: "shop", Name: "checkout"},
		HPAs:   []model.Ref{{Kind: "HorizontalPodAutoscaler", Namespace: "shop", Name: "checkout"}},
		Nodes:  []string{"node-a", "node-b"},
		Pods: []corev1.Pod{
			{ObjectMeta: metav1.ObjectMeta{Name: "p1"}, Spec: corev1.PodSpec{NodeName: "node-b"}},
			{ObjectMeta: metav1.ObjectMeta{Name: "p0"}, Spec: corev1.PodSpec{NodeName: "node-a"}},
		},
	}
	got, err := New().Collect(context.Background(), &source.Env{Clients: clients}, subj, model.NewWindow(at, 2*time.Hour, 15*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		"scaled 6 -> 3":                        false,
		"node node-b joined, pods rescheduled": false,
		"node node-a cordoned":                 false,
	}
	for _, e := range got {
		if _, ok := want[e.Summary]; ok {
			want[e.Summary] = true
		}
	}
	for summary, ok := range want {
		if !ok {
			t.Fatalf("missing %q in %#v", summary, got)
		}
	}
}

func TestScaleFromStatus(t *testing.T) {
	at := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	ts := metav1.NewTime(at.Add(-4 * time.Minute))
	hpa := &autoscalingv2.HorizontalPodAutoscaler{
		ObjectMeta: metav1.ObjectMeta{Name: "checkout", Namespace: "shop"},
		Status: autoscalingv2.HorizontalPodAutoscalerStatus{
			DesiredReplicas: 3,
			LastScaleTime:   &ts,
		},
	}
	clients := kube.NewFake("shop", kube.Bundle{Typed: []runtime.Object{hpa}})
	subj := &subject.Subject{
		Target: model.Ref{Kind: "Deployment", Namespace: "shop", Name: "checkout"},
		HPAs:   []model.Ref{{Kind: "HorizontalPodAutoscaler", Namespace: "shop", Name: "checkout"}},
	}
	got, err := New().Collect(context.Background(), &source.Env{Clients: clients}, subj, model.NewWindow(at, time.Hour, time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Summary != "scaled to 3" {
		t.Fatalf("got %#v", got)
	}
}
