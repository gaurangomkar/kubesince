// Package events reads warning Events plus pod termination state (OOM, restarts, evictions).
package events

import (
	"context"
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
	eventsv1 "k8s.io/api/events/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/gaurangomkar/kubesince/internal/kube"
	"github.com/gaurangomkar/kubesince/internal/model"
	"github.com/gaurangomkar/kubesince/internal/source"
	"github.com/gaurangomkar/kubesince/internal/subject"
)

// Source reads events and pod status.
type Source struct{}

// New returns the events source.
func New() *Source { return &Source{} }

// Name is the source id.
func (s *Source) Name() string { return model.SourceEvents }

// Available checks that Events can be listed.
func (s *Source) Available(ctx context.Context, env *source.Env) (bool, string) {
	if env == nil || env.Clients == nil || env.Clients.Typed == nil {
		return false, "no cluster client"
	}
	_, err := env.Clients.Typed.CoreV1().Events(env.Namespace()).List(ctx, metav1.ListOptions{Limit: 1})
	if err != nil {
		return false, "cannot list events: " + kube.Short(err)
	}
	return true, ""
}

// Collect emits pod terminations and warning events for the subject.
func (s *Source) Collect(ctx context.Context, env *source.Env, subj *subject.Subject, w model.Window) ([]model.Event, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if subj == nil || env == nil || env.Clients == nil || env.Clients.Typed == nil {
		return nil, nil
	}
	var out []model.Event
	covered := map[string]struct{}{}
	for i := range subj.Pods {
		pod := &subj.Pods[i]
		out = append(out, podStatusEvents(pod, w, covered)...)
	}
	coreEvents, err := env.Clients.Typed.CoreV1().Events(subj.Target.Namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		if source.Soft(err) {
			env.Warn("events: " + kube.Short(err))
		} else {
			return nil, err
		}
	} else {
		for i := range coreEvents.Items {
			ev := coreEvent(&coreEvents.Items[i], subj, w, covered)
			if ev != nil {
				out = append(out, *ev)
			}
		}
	}
	v1events, err := env.Clients.Typed.EventsV1().Events(subj.Target.Namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		if !source.Soft(err) {
			env.Warn("events: " + kube.Short(err))
		}
	} else {
		for i := range v1events.Items {
			ev := newEvent(&v1events.Items[i], subj, w, covered)
			if ev != nil {
				out = append(out, *ev)
			}
		}
	}
	return out, nil
}

func podStatusEvents(pod *corev1.Pod, w model.Window, covered map[string]struct{}) []model.Event {
	var out []model.Event
	ref := model.Ref{Kind: "Pod", Namespace: pod.Namespace, Name: pod.Name}
	for _, cs := range pod.Status.ContainerStatuses {
		term := cs.LastTerminationState.Terminated
		if term == nil || !w.Contains(term.FinishedAt.Time) {
			continue
		}
		var kind model.Kind
		var summary string
		switch {
		case term.Reason == "OOMKilled":
			kind = model.KindOOM
			summary = fmt.Sprintf("OOMKilled, exit %d, restarts %d", term.ExitCode, cs.RestartCount)
			covered[pod.Namespace+"/"+pod.Name+"/oom"] = struct{}{}
		case cs.RestartCount > 0:
			kind = model.KindRestart
			summary = fmt.Sprintf("restarted, exit %d, restarts %d", term.ExitCode, cs.RestartCount)
			if term.Reason != "" {
				summary += ", reason " + term.Reason
			}
		default:
			continue
		}
		if cs.Name != "" && len(pod.Status.ContainerStatuses) > 1 {
			summary = cs.Name + " " + summary
		}
		out = append(out, model.Event{
			Time:       term.FinishedAt.Time,
			Source:     model.SourceEvents,
			Kind:       kind,
			Object:     ref,
			Summary:    summary,
			Headline:   summary + " (pod " + pod.Name + ")",
			Confidence: model.ConfidenceExact,
			Relation:   model.RelationTarget,
			Details:    map[string]string{"container": cs.Name, "reason": term.Reason},
		})
	}
	if pod.Status.Reason == "Evicted" && pod.DeletionTimestamp != nil && w.Contains(pod.DeletionTimestamp.Time) {
		msg := strings.TrimSpace(pod.Status.Message)
		summary := "evicted"
		if msg != "" {
			summary = "evicted: " + model.Truncate(msg, 120)
		}
		covered[pod.Namespace+"/"+pod.Name+"/evicted"] = struct{}{}
		out = append(out, model.Event{
			Time:       pod.DeletionTimestamp.Time,
			Source:     model.SourceEvents,
			Kind:       model.KindEviction,
			Object:     ref,
			Summary:    summary,
			Headline:   summary + " (pod " + pod.Name + ")",
			Confidence: model.ConfidenceExact,
			Relation:   model.RelationTarget,
		})
	}
	return out
}

func coreEvent(ev *corev1.Event, subj *subject.Subject, w model.Window, covered map[string]struct{}) *model.Event {
	if !interesting(ev.Type, ev.Reason) {
		return nil
	}
	if skipCovered(ev.Reason, ev.InvolvedObject.Namespace, ev.InvolvedObject.Name, covered) {
		return nil
	}
	ts := eventTime(ev)
	if !w.Contains(ts) {
		return nil
	}
	rel, ok := match(subj, ev.InvolvedObject.Kind, ev.InvolvedObject.Namespace, ev.InvolvedObject.Name)
	if !ok {
		return nil
	}
	return build(ts, ev.Reason, ev.Message, ev.InvolvedObject.Kind, ev.InvolvedObject.Namespace, ev.InvolvedObject.Name, rel)
}

func newEvent(ev *eventsv1.Event, subj *subject.Subject, w model.Window, covered map[string]struct{}) *model.Event {
	if !interesting(ev.Type, ev.Reason) {
		return nil
	}
	ns := ev.Regarding.Namespace
	if ns == "" {
		ns = ev.Namespace
	}
	if skipCovered(ev.Reason, ns, ev.Regarding.Name, covered) {
		return nil
	}
	ts := ev.EventTime.Time
	if ev.Series != nil && !ev.Series.LastObservedTime.IsZero() {
		ts = ev.Series.LastObservedTime.Time
	}
	if !w.Contains(ts) {
		return nil
	}
	rel, ok := match(subj, ev.Regarding.Kind, ns, ev.Regarding.Name)
	if !ok {
		return nil
	}
	return build(ts, ev.Reason, ev.Note, ev.Regarding.Kind, ns, ev.Regarding.Name, rel)
}
