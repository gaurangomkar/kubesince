// Package workload reads ReplicaSet and ControllerRevision history and diffs the pod template.
package workload

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/gaurangomkar/kubesince/internal/kube"
	"github.com/gaurangomkar/kubesince/internal/model"
	"github.com/gaurangomkar/kubesince/internal/source"
	"github.com/gaurangomkar/kubesince/internal/subject"
)

const revisionAnnotation = "deployment.kubernetes.io/revision"

// Source reads workload revision history.
type Source struct{}

// New returns the workload source.
func New() *Source { return &Source{} }

// Name is the source id.
func (s *Source) Name() string { return model.SourceWorkload }

// Available checks that ReplicaSets can be listed. ControllerRevisions live in the same API.
func (s *Source) Available(ctx context.Context, env *source.Env) (bool, string) {
	if env == nil || env.Clients == nil || env.Clients.Typed == nil {
		return false, "no cluster client"
	}
	_, err := env.Clients.Typed.AppsV1().ReplicaSets(env.Namespace()).List(ctx, metav1.ListOptions{Limit: 1})
	if err != nil {
		return false, "cannot list replicasets: " + kube.Short(err)
	}
	return true, ""
}

// Collect emits one event per revision whose creation time falls in the window.
func (s *Source) Collect(ctx context.Context, env *source.Env, subj *subject.Subject, w model.Window) ([]model.Event, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if subj == nil || env == nil || env.Clients == nil {
		return nil, nil
	}
	switch subj.Target.Kind {
	case "Deployment":
		return s.fromReplicaSets(ctx, env, subj, w)
	case "StatefulSet", "DaemonSet":
		return s.fromControllerRevisions(ctx, env, subj, w)
	default:
		return nil, nil
	}
}

type revision struct {
	n    int
	name string
	at   time.Time
	tmpl corev1.PodTemplateSpec
	what string // ReplicaSet or ControllerRevision
}

func (s *Source) fromReplicaSets(ctx context.Context, env *source.Env, subj *subject.Subject, w model.Window) ([]model.Event, error) {
	list, err := env.Clients.Typed.AppsV1().ReplicaSets(subj.Target.Namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		if source.Soft(err) {
			env.Warn("workload: " + kube.Short(err))
			return nil, nil
		}
		return nil, err
	}
	var revs []revision
	for i := range list.Items {
		rs := &list.Items[i]
		if !ownedBy(rs, subj.Target.Kind, subj.Target.Name) {
			continue
		}
		n, _ := strconv.Atoi(rs.Annotations[revisionAnnotation])
		revs = append(revs, revision{
			n:    n,
			name: rs.Name,
			at:   rs.CreationTimestamp.Time,
			tmpl: rs.Spec.Template,
			what: "ReplicaSet",
		})
	}
	return eventsFrom(revs, subj, w, env.ShowValues), nil
}

func (s *Source) fromControllerRevisions(ctx context.Context, env *source.Env, subj *subject.Subject, w model.Window) ([]model.Event, error) {
	list, err := env.Clients.Typed.AppsV1().ControllerRevisions(subj.Target.Namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		if source.Soft(err) {
			env.Warn("workload: " + kube.Short(err))
			return nil, nil
		}
		return nil, err
	}
	var revs []revision
	for i := range list.Items {
		cr := &list.Items[i]
		if !ownedBy(cr, subj.Target.Kind, subj.Target.Name) {
			continue
		}
		tmpl, err := templateFromRevision(cr)
		if err != nil {
			env.Warn(fmt.Sprintf("workload: controllerrevision %s: %s", cr.Name, kube.Short(err)))
			continue
		}
		revs = append(revs, revision{
			n:    int(cr.Revision),
			name: cr.Name,
			at:   cr.CreationTimestamp.Time,
			tmpl: tmpl,
			what: "ControllerRevision",
		})
	}
	return eventsFrom(revs, subj, w, env.ShowValues), nil
}

func eventsFrom(revs []revision, subj *subject.Subject, w model.Window, showValues bool) []model.Event {
	sort.SliceStable(revs, func(i, j int) bool {
		if revs[i].n != revs[j].n {
			return revs[i].n < revs[j].n
		}
		return revs[i].at.Before(revs[j].at)
	})
	ids := make([]string, len(revs))
	for i := range revs {
		ids[i] = templateID(revs[i].tmpl)
	}
	var out []model.Event
	for i := range revs {
		rev := revs[i]
		if !w.Contains(rev.at) {
			continue
		}
		var prev *corev1.PodTemplateSpec
		prevRev := ""
		prevID := ""
		if i > 0 {
			prev = &revs[i-1].tmpl
			prevRev = strconv.Itoa(revs[i-1].n)
			prevID = ids[i-1]
		}
		prev2 := ""
		if i >= 2 {
			prev2 = ids[i-2]
		}
		diff := diffTemplates(prev, rev.tmpl, showValues)
		text := diff.Text()
		if text == "" {
			text = "pod template changed"
		}
		kind := model.KindRollout
		if hasKey(diff.Changes(), "image") {
			kind = model.KindImageChange
		}
		summary := fmt.Sprintf("%s, revision %d", text, rev.n)
		headline := fmt.Sprintf("%s (%s %s, revision %d)", text, rev.what, rev.name, rev.n)
		out = append(out, model.Event{
			Time:       rev.at,
			Source:     model.SourceWorkload,
			Kind:       kind,
			Object:     subj.Target,
			Summary:    summary,
			Headline:   headline,
			Confidence: model.ConfidenceExact,
			Relation:   model.RelationTarget,
			Details: map[string]string{
				"revision":       strconv.Itoa(rev.n),
				"object":         rev.name,
				"template":       ids[i],
				"prev_template":  prevID,
				"prev2_template": prev2,
				"prev_revision":  prevRev,
				"changes":        diff.Changes(),
			},
		})
	}
	return out
}

func ownedBy(obj metav1.Object, kind, name string) bool {
	for _, r := range obj.GetOwnerReferences() {
		if r.Kind == kind && r.Name == name {
			return true
		}
	}
	return false
}

func templateFromRevision(cr *appsv1.ControllerRevision) (corev1.PodTemplateSpec, error) {
	raw := cr.Data.Raw
	if len(raw) == 0 {
		return corev1.PodTemplateSpec{}, fmt.Errorf("empty revision data")
	}
	var wrapped struct {
		Spec struct {
			Template corev1.PodTemplateSpec `json:"template"`
		} `json:"spec"`
		Template corev1.PodTemplateSpec `json:"template"`
	}
	if err := json.Unmarshal(raw, &wrapped); err != nil {
		return corev1.PodTemplateSpec{}, err
	}
	if len(wrapped.Spec.Template.Spec.Containers) > 0 || len(wrapped.Spec.Template.Spec.InitContainers) > 0 {
		return wrapped.Spec.Template, nil
	}
	if len(wrapped.Template.Spec.Containers) > 0 {
		return wrapped.Template, nil
	}
	// A revision can still be a real template with no containers yet. Prefer spec.template.
	if wrapped.Spec.Template.Spec.RestartPolicy != "" || len(wrapped.Spec.Template.Labels) > 0 {
		return wrapped.Spec.Template, nil
	}
	return wrapped.Spec.Template, nil
}
