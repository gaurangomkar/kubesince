// Package scaling reads HPA scale events and node joins, cordons and taints.
package scaling

import (
	"context"
	"fmt"
	"regexp"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/gaurangomkar/kubesince/internal/kube"
	"github.com/gaurangomkar/kubesince/internal/model"
	"github.com/gaurangomkar/kubesince/internal/source"
	"github.com/gaurangomkar/kubesince/internal/subject"
)

var (
	reFromTo = regexp.MustCompile(`(?i)\bfrom\s+(\d+)\s+to\s+(\d+)`)
	reNew    = regexp.MustCompile(`(?i)new size:\s*(\d+)`)
	reOld    = regexp.MustCompile(`(?i)(?:old|previous) size:\s*(\d+)`)
)

// Source reads scale and node changes.
type Source struct{}

// New returns the scaling source.
func New() *Source { return &Source{} }

// Name is the source id.
func (s *Source) Name() string { return model.SourceScaling }

// Available is true when nodes or HPAs can be listed.
func (s *Source) Available(ctx context.Context, env *source.Env) (bool, string) {
	if env == nil || env.Clients == nil || env.Clients.Typed == nil {
		return false, "no cluster client"
	}
	_, nodeErr := env.Clients.Typed.CoreV1().Nodes().List(ctx, metav1.ListOptions{Limit: 1})
	_, hpaErr := env.Clients.Typed.AutoscalingV2().HorizontalPodAutoscalers(env.Namespace()).List(ctx, metav1.ListOptions{Limit: 1})
	if nodeErr == nil || hpaErr == nil {
		return true, ""
	}
	return false, "cannot list nodes (" + kube.Short(nodeErr) + ") or hpas (" + kube.Short(hpaErr) + ")"
}

// Collect emits HPA scale moves and node changes for nodes that ran the pods.
func (s *Source) Collect(ctx context.Context, env *source.Env, subj *subject.Subject, w model.Window) ([]model.Event, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if subj == nil || env == nil || env.Clients == nil || env.Clients.Typed == nil {
		return nil, nil
	}
	var out []model.Event
	hpaEvents, err := s.scales(ctx, env, subj, w)
	if err != nil {
		return nil, err
	}
	out = append(out, hpaEvents...)
	nodeEvents, err := s.nodes(ctx, env, subj, w)
	if err != nil {
		return nil, err
	}
	out = append(out, nodeEvents...)
	return out, nil
}

func (s *Source) scales(ctx context.Context, env *source.Env, subj *subject.Subject, w model.Window) ([]model.Event, error) {
	if len(subj.HPAs) == 0 {
		return nil, nil
	}
	list, err := env.Clients.Typed.CoreV1().Events(subj.Target.Namespace).List(ctx, metav1.ListOptions{})
	if err != nil && !source.Soft(err) {
		return nil, err
	}
	var out []model.Event
	seen := map[string]struct{}{}
	if err == nil {
		for _, ref := range subj.HPAs {
			for i := range list.Items {
				ev := &list.Items[i]
				if ev.Reason != "SuccessfulRescale" || ev.InvolvedObject.Name != ref.Name {
					continue
				}
				ts := ev.LastTimestamp.Time
				if ts.IsZero() {
					ts = ev.FirstTimestamp.Time
				}
				if !w.Contains(ts) {
					continue
				}
				summary := scaleSummary(ev.Message, 0)
				out = append(out, scaleEvent(ts, ref, summary))
				seen[ref.Namespace+"/"+ref.Name] = struct{}{}
			}
		}
	}
	for _, ref := range subj.HPAs {
		if _, ok := seen[ref.Namespace+"/"+ref.Name]; ok {
			continue
		}
		hpa, err := env.Clients.Typed.AutoscalingV2().HorizontalPodAutoscalers(ref.Namespace).Get(ctx, ref.Name, metav1.GetOptions{})
		if err != nil {
			if source.Soft(err) {
				continue
			}
			return nil, err
		}
		if hpa.Status.LastScaleTime == nil || !w.Contains(hpa.Status.LastScaleTime.Time) {
			continue
		}
		summary := fmt.Sprintf("scaled to %d", hpa.Status.DesiredReplicas)
		out = append(out, scaleEvent(hpa.Status.LastScaleTime.Time, ref, summary))
	}
	return out, nil
}

func scaleEvent(ts time.Time, ref model.Ref, summary string) model.Event {
	return model.Event{
		Time:       ts,
		Source:     model.SourceScaling,
		Kind:       model.KindScale,
		Object:     ref,
		Summary:    summary,
		Headline:   "HPA " + summary,
		Confidence: model.ConfidenceExact,
		Relation:   model.RelationDependency,
	}
}

func (s *Source) nodes(ctx context.Context, env *source.Env, subj *subject.Subject, w model.Window) ([]model.Event, error) {
	var out []model.Event
	for _, name := range subj.Nodes {
		node, err := env.Clients.Typed.CoreV1().Nodes().Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			if source.Soft(err) {
				continue
			}
			return nil, err
		}
		if w.Contains(node.CreationTimestamp.Time) {
			summary := "node " + node.Name + " joined"
			if podsOn(subj, node.Name) {
				summary += ", pods rescheduled"
			}
			out = append(out, model.Event{
				Time:       node.CreationTimestamp.Time,
				Source:     model.SourceScaling,
				Kind:       model.KindNodeChange,
				Object:     model.Ref{Kind: "Node", Name: node.Name},
				Summary:    summary,
				Headline:   summary,
				Confidence: model.ConfidenceExact,
				Relation:   model.RelationDependency,
			})
		}
		for _, taint := range node.Spec.Taints {
			if taint.TimeAdded == nil || !w.Contains(taint.TimeAdded.Time) {
				continue
			}
			summary := taintSummary(node.Name, taint)
			out = append(out, model.Event{
				Time:       taint.TimeAdded.Time,
				Source:     model.SourceScaling,
				Kind:       model.KindNodeChange,
				Object:     model.Ref{Kind: "Node", Name: node.Name},
				Summary:    summary,
				Headline:   summary,
				Confidence: model.ConfidenceExact,
				Relation:   model.RelationDependency,
				Details:    map[string]string{"taint": taint.Key},
			})
		}
	}
	return out, nil
}

func scaleSummary(msg string, fallback int32) string {
	if m := reFromTo.FindStringSubmatch(msg); len(m) == 3 {
		return fmt.Sprintf("scaled %s -> %s", m[1], m[2])
	}
	var from, to string
	if m := reOld.FindStringSubmatch(msg); len(m) == 2 {
		from = m[1]
	}
	if m := reNew.FindStringSubmatch(msg); len(m) == 2 {
		to = m[1]
	}
	if from != "" && to != "" {
		return fmt.Sprintf("scaled %s -> %s", from, to)
	}
	if to != "" {
		return "scaled to " + to
	}
	if fallback > 0 {
		return fmt.Sprintf("scaled to %d", fallback)
	}
	return "scaled"
}

func taintSummary(node string, taint corev1.Taint) string {
	if taint.Key == "node.kubernetes.io/unschedulable" {
		return "node " + node + " cordoned"
	}
	val := taint.Key
	if taint.Value != "" {
		val = taint.Key + "=" + taint.Value
	}
	return fmt.Sprintf("node %s tainted %s:%s", node, val, taint.Effect)
}

func podsOn(subj *subject.Subject, node string) bool {
	for i := range subj.Pods {
		if subj.Pods[i].Spec.NodeName == node {
			return true
		}
	}
	return false
}
