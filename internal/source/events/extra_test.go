package events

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

func TestAvailableAndDuplicateOOM(t *testing.T) {
	ok, why := New().Available(context.Background(), &source.Env{})
	if ok || why == "" {
		t.Fatalf("%v %q", ok, why)
	}
	clients := kube.NewFake("shop", kube.Bundle{})
	ok, why = New().Available(context.Background(), &source.Env{Clients: clients})
	if !ok || why != "" {
		t.Fatalf("%v %q", ok, why)
	}
	at := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	pod := corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "p", Namespace: "shop"},
		Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{
			Name: "app", RestartCount: 1,
			LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
				Reason: "OOMKilled", ExitCode: 137, FinishedAt: metav1.NewTime(at.Add(-time.Minute)),
			}},
		}}},
	}
	ev := &corev1.Event{
		ObjectMeta:     metav1.ObjectMeta{Name: "oom", Namespace: "shop"},
		InvolvedObject: corev1.ObjectReference{Kind: "Pod", Namespace: "shop", Name: "p"},
		Reason:         "OOMKilled", Message: "oom", Type: corev1.EventTypeWarning,
		EventTime: metav1.MicroTime{Time: at.Add(-time.Minute)},
	}
	clients = kube.NewFake("shop", kube.Bundle{Typed: []runtime.Object{ev}})
	subj := &subject.Subject{Target: model.Ref{Kind: "Deployment", Namespace: "shop", Name: "checkout"}, Pods: []corev1.Pod{pod}}
	got, err := New().Collect(context.Background(), &source.Env{Clients: clients}, subj, model.NewWindow(at, time.Hour, time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	ooms := 0
	for _, e := range got {
		if e.Kind == model.KindOOM {
			ooms++
		}
	}
	if ooms != 1 {
		t.Fatalf("duplicate oom events: %#v", got)
	}
}
