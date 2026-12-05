package events

import (
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/gaurangomkar/kubesince/internal/model"
	"github.com/gaurangomkar/kubesince/internal/subject"
)

func build(ts time.Time, reason, message, kind, ns, name string, rel model.Relation) *model.Event {
	summary := reason
	if msg := strings.TrimSpace(message); msg != "" {
		summary = reason + ": " + model.Truncate(oneLine(msg), 140)
	}
	k := model.KindWarningEvent
	if reason == "Evicted" {
		k = model.KindEviction
	}
	if kind == "" {
		kind = "Event"
	}
	return &model.Event{
		Time:       ts,
		Source:     model.SourceEvents,
		Kind:       k,
		Object:     model.Ref{Kind: kind, Namespace: ns, Name: name},
		Summary:    summary,
		Headline:   summary,
		Confidence: model.ConfidenceExact,
		Relation:   rel,
		Details:    map[string]string{"reason": reason},
	}
}

func interesting(typ, reason string) bool {
	switch reason {
	case "SuccessfulRescale", "ScalingReplicaSet", "Pulled", "Started", "Created", "Scheduled", "SuccessfulCreate", "SuccessfulDelete":
		return false
	case "Unhealthy", "BackOff", "Evicted", "Killing", "FailedScheduling", "FailedMount", "Failed", "ProbeWarning", "OOMKilling":
		return true
	}
	return typ == corev1.EventTypeWarning
}

func skipCovered(reason, ns, name string, covered map[string]struct{}) bool {
	switch reason {
	case "OOMKilled", "OOMKilling":
		_, ok := covered[ns+"/"+name+"/oom"]
		return ok
	case "Evicted":
		_, ok := covered[ns+"/"+name+"/evicted"]
		return ok
	default:
		return false
	}
}

func match(subj *subject.Subject, kind, ns, name string) (model.Relation, bool) {
	if subj == nil || name == "" {
		return "", false
	}
	if strings.EqualFold(kind, subj.Target.Kind) && ns == subj.Target.Namespace && name == subj.Target.Name {
		return model.RelationTarget, true
	}
	for i := range subj.Pods {
		if subj.Pods[i].Name == name && subj.Pods[i].Namespace == ns && (kind == "" || strings.EqualFold(kind, "Pod")) {
			return model.RelationTarget, true
		}
	}
	for _, r := range append(append(append([]model.Ref{}, subj.ConfigMaps...), subj.Secrets...), subj.HPAs...) {
		if strings.EqualFold(r.Kind, kind) && r.Namespace == ns && r.Name == name {
			return model.RelationDependency, true
		}
	}
	for _, r := range subj.Services {
		if strings.EqualFold(r.Kind, kind) && r.Namespace == ns && r.Name == name {
			return model.RelationDependency, true
		}
	}
	return "", false
}

func eventTime(ev *corev1.Event) time.Time {
	if !ev.EventTime.IsZero() {
		return ev.EventTime.Time
	}
	if !ev.LastTimestamp.IsZero() {
		return ev.LastTimestamp.Time
	}
	if ev.Series != nil && !ev.Series.LastObservedTime.IsZero() {
		return ev.Series.LastObservedTime.Time
	}
	return ev.FirstTimestamp.Time
}

func oneLine(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.Join(strings.Fields(s), " ")
}
