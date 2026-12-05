package events

import (
	"context"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	eventsv1 "k8s.io/api/events/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/gaurangomkar/kubesince/internal/kube"
	"github.com/gaurangomkar/kubesince/internal/model"
	"github.com/gaurangomkar/kubesince/internal/source"
	"github.com/gaurangomkar/kubesince/internal/subject"
)

func TestPodOOMAndWarnings(t *testing.T) {
	at := time.Date(2026, 12, 5, 2, 14, 0, 0, time.UTC)
	oomAt := time.Date(2026, 12, 5, 2, 13, 20, 0, time.UTC)
	pod := corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "checkout-7c9d-x2", Namespace: "shop"},
		Status: corev1.PodStatus{
			ContainerStatuses: []corev1.ContainerStatus{{
				Name:         "app",
				RestartCount: 3,
				LastTerminationState: corev1.ContainerState{
					Terminated: &corev1.ContainerStateTerminated{
						ExitCode: 137, Reason: "OOMKilled", FinishedAt: metav1.NewTime(oomAt),
					},
				},
			}},
		},
	}
	warn := &corev1.Event{
		ObjectMeta:     metav1.ObjectMeta{Name: "unhealthy", Namespace: "shop"},
		InvolvedObject: corev1.ObjectReference{Kind: "Pod", Namespace: "shop", Name: pod.Name},
		Reason:         "Unhealthy",
		Message:        "Liveness probe failed",
		Type:           corev1.EventTypeWarning,
		LastTimestamp:  metav1.NewTime(oomAt.Add(-time.Minute)),
	}
	normal := &corev1.Event{
		ObjectMeta:     metav1.ObjectMeta{Name: "pulled", Namespace: "shop"},
		InvolvedObject: corev1.ObjectReference{Kind: "Pod", Namespace: "shop", Name: pod.Name},
		Reason:         "Pulled",
		Message:        "pulled image",
		Type:           corev1.EventTypeNormal,
		LastTimestamp:  metav1.NewTime(oomAt),
	}
	old := &corev1.Event{
		ObjectMeta:     metav1.ObjectMeta{Name: "old", Namespace: "shop"},
		InvolvedObject: corev1.ObjectReference{Kind: "Pod", Namespace: "shop", Name: pod.Name},
		Reason:         "BackOff",
		Message:        "back off",
		Type:           corev1.EventTypeWarning,
		LastTimestamp:  metav1.NewTime(at.Add(-48 * time.Hour)),
	}
	other := &corev1.Event{
		ObjectMeta:     metav1.ObjectMeta{Name: "other", Namespace: "shop"},
		InvolvedObject: corev1.ObjectReference{Kind: "Pod", Namespace: "shop", Name: "someone-else"},
		Reason:         "BackOff",
		Type:           corev1.EventTypeWarning,
		LastTimestamp:  metav1.NewTime(oomAt),
	}
	clients := kube.NewFake("shop", kube.Bundle{Typed: []runtime.Object{warn, normal, old, other}})
	subj := &subject.Subject{
		Target: model.Ref{Kind: "Deployment", Namespace: "shop", Name: "checkout"},
		Pods:   []corev1.Pod{pod},
	}
	ev, err := New().Collect(context.Background(), &source.Env{Clients: clients}, subj, model.NewWindow(at, 2*time.Hour, 15*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	var oom, unhealthy int
	for _, e := range ev {
		switch e.Kind {
		case model.KindOOM:
			oom++
			if e.Summary != "OOMKilled, exit 137, restarts 3" {
				t.Fatalf("summary %q", e.Summary)
			}
		case model.KindWarningEvent:
			unhealthy++
			if !strings.Contains(e.Summary, "Liveness probe failed") {
				t.Fatalf("warning %q", e.Summary)
			}
		default:
			t.Fatalf("unexpected %#v", e)
		}
	}
	if oom != 1 || unhealthy != 1 {
		t.Fatalf("oom %d unhealthy %d events %#v", oom, unhealthy, ev)
	}
}

func TestEvictionAndRestart(t *testing.T) {
	at := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	gone := metav1.NewTime(at.Add(-5 * time.Minute))
	pod := corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "checkout-a", Namespace: "shop", DeletionTimestamp: &gone},
		Status: corev1.PodStatus{
			Reason:  "Evicted",
			Message: "The node was low on resource: memory.",
			ContainerStatuses: []corev1.ContainerStatus{{
				Name: "app", RestartCount: 2,
				LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
					ExitCode: 1, Reason: "Error", FinishedAt: metav1.NewTime(at.Add(-6 * time.Minute)),
				}},
			}},
		},
	}
	subj := &subject.Subject{Pods: []corev1.Pod{pod}, Target: model.Ref{Kind: "Deployment", Namespace: "shop", Name: "checkout"}}
	clients := kube.NewFake("shop", kube.Bundle{})
	ev, err := New().Collect(context.Background(), &source.Env{Clients: clients}, subj, model.NewWindow(at, time.Hour, time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(ev) != 2 {
		t.Fatalf("got %#v", ev)
	}
}

func TestEventsV1(t *testing.T) {
	at := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	ev := &eventsv1.Event{
		ObjectMeta: metav1.ObjectMeta{Name: "probe", Namespace: "shop"},
		EventTime:  metav1.MicroTime{Time: at.Add(-2 * time.Minute)},
		Reason:     "Unhealthy",
		Note:       "Readiness probe failed",
		Type:       corev1.EventTypeWarning,
		Regarding:  corev1.ObjectReference{Kind: "Pod", Namespace: "shop", Name: "checkout-a"},
	}
	clients := kube.NewFake("shop", kube.Bundle{Typed: []runtime.Object{ev}})
	subj := &subject.Subject{
		Target: model.Ref{Kind: "Deployment", Namespace: "shop", Name: "checkout"},
		Pods:   []corev1.Pod{{ObjectMeta: metav1.ObjectMeta{Name: "checkout-a", Namespace: "shop"}}},
	}
	got, err := New().Collect(context.Background(), &source.Env{Clients: clients}, subj, model.NewWindow(at, time.Hour, time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !strings.Contains(got[0].Summary, "Readiness probe failed") {
		t.Fatalf("got %#v", got)
	}
}
