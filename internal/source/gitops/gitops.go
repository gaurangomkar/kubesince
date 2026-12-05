// Package gitops reads Argo CD Application history and Flux status.
// The CRDs are fetched as unstructured objects. Their Go modules are not imported.
package gitops

import (
	"context"
	"fmt"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/gaurangomkar/kubesince/internal/kube"
	"github.com/gaurangomkar/kubesince/internal/model"
	"github.com/gaurangomkar/kubesince/internal/source"
	"github.com/gaurangomkar/kubesince/internal/subject"
)

// Source reads Argo CD and Flux.
type Source struct{}

// New returns the gitops source.
func New() *Source { return &Source{} }

// Name is the source id.
func (s *Source) Name() string { return model.SourceGitOps }

// Available reports whether any of the Argo CD or Flux CRDs can be listed.
func (s *Source) Available(ctx context.Context, env *source.Env) (bool, string) {
	if env == nil || env.Clients == nil || env.Clients.Dynamic == nil {
		return false, "no cluster client"
	}
	gvrs := []schema.GroupVersionResource{
		kube.ApplicationGVR, kube.KustomizationGVR, kube.HelmReleaseV2GVR,
		kube.HelmReleaseV2Beta2GVR, kube.HelmReleaseV2Beta1GVR,
	}
	var hard error
	for _, gvr := range gvrs {
		_, err := env.Clients.Dynamic.Resource(gvr).Namespace(env.Namespace()).List(ctx, metav1.ListOptions{Limit: 1})
		if err == nil {
			return true, ""
		}
		if source.Soft(err) {
			continue
		}
		hard = err
	}
	if hard != nil {
		return false, "cannot list gitops CRDs: " + kube.Short(hard)
	}
	return false, "Argo CD and Flux CRDs are not installed"
}

// Collect emits sync events whose timestamp falls in the window.
func (s *Source) Collect(ctx context.Context, env *source.Env, subj *subject.Subject, w model.Window) ([]model.Event, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if subj == nil || env == nil || env.Clients == nil || env.Clients.Dynamic == nil {
		return nil, nil
	}
	var out []model.Event
	ns := []string{subj.Target.Namespace}
	if subj.Target.Namespace != "argocd" {
		ns = append(ns, "argocd")
	}
	for _, n := range ns {
		ev, err := s.applications(ctx, env, subj, w, n)
		if err != nil {
			return out, err
		}
		out = append(out, ev...)
	}
	for _, gvr := range []schema.GroupVersionResource{kube.KustomizationGVR, kube.HelmReleaseV2GVR, kube.HelmReleaseV2Beta2GVR, kube.HelmReleaseV2Beta1GVR} {
		ev, err := s.flux(ctx, env, subj, w, gvr)
		if err != nil {
			return out, err
		}
		out = append(out, ev...)
	}
	return out, nil
}

func (s *Source) applications(ctx context.Context, env *source.Env, subj *subject.Subject, w model.Window, ns string) ([]model.Event, error) {
	list, err := env.Clients.Dynamic.Resource(kube.ApplicationGVR).Namespace(ns).List(ctx, metav1.ListOptions{})
	if err != nil {
		if source.Soft(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []model.Event
	for i := range list.Items {
		obj := &list.Items[i]
		rel, ok := appMatch(obj, subj)
		if !ok {
			continue
		}
		out = append(out, argoHistory(obj, subj, w, rel)...)
	}
	return out, nil
}

func (s *Source) flux(ctx context.Context, env *source.Env, subj *subject.Subject, w model.Window, gvr schema.GroupVersionResource) ([]model.Event, error) {
	list, err := env.Clients.Dynamic.Resource(gvr).Namespace(subj.Target.Namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		if source.Soft(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []model.Event
	for i := range list.Items {
		obj := &list.Items[i]
		if !fluxMatch(obj, subj) {
			continue
		}
		out = append(out, fluxHistory(obj, w)...)
	}
	return out, nil
}

func appMatch(obj *unstructured.Unstructured, subj *subject.Subject) (model.Relation, bool) {
	dest := str(obj.Object, "spec", "destination", "namespace")
	resources, _, _ := unstructured.NestedSlice(obj.Object, "status", "resources")
	for _, item := range resources {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		kind := str(m, "kind")
		name := str(m, "name")
		ns := str(m, "namespace")
		if ns == "" {
			ns = dest
		}
		if strings.EqualFold(kind, subj.Target.Kind) && name == subj.Target.Name && (ns == subj.Target.Namespace || ns == "") {
			return model.RelationDependency, true
		}
	}
	if dest == subj.Target.Namespace || (dest == "" && obj.GetNamespace() == subj.Target.Namespace) {
		return model.RelationSameNamespace, true
	}
	return "", false
}

func argoHistory(obj *unstructured.Unstructured, subj *subject.Subject, w model.Window, rel model.Relation) []model.Event {
	user := str(obj.Object, "status", "operationState", "operation", "initiatedBy", "username")
	finished := parseTime(str(obj.Object, "status", "operationState", "finishedAt"))
	hist, _, _ := unstructured.NestedSlice(obj.Object, "status", "history")
	ref := model.Ref{Kind: "Application", Namespace: obj.GetNamespace(), Name: obj.GetName()}
	var out []model.Event
	for _, item := range hist {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		ts := parseTime(str(m, "deployedAt"))
		if !w.Contains(ts) {
			continue
		}
		rev := shortRev(str(m, "revision"))
		summary := "synced revision " + rev
		if user != "" && !finished.IsZero() && finished.Sub(ts) < time.Minute && ts.Sub(finished) < time.Minute {
			summary += " by " + user
		}
		out = append(out, model.Event{
			Time:       ts,
			Source:     model.SourceGitOps,
			Kind:       model.KindGitOpsSync,
			Object:     ref,
			Summary:    summary,
			Headline:   fmt.Sprintf("Argo CD %s %s", obj.GetName(), summary),
			Confidence: model.ConfidenceExact,
			Relation:   rel,
			Details:    map[string]string{"revision": str(m, "revision"), "app": obj.GetName()},
		})
	}
	return out
}

func fluxMatch(obj *unstructured.Unstructured, subj *subject.Subject) bool {
	target := str(obj.Object, "spec", "targetNamespace")
	if target == "" {
		target = obj.GetNamespace()
	}
	if target != subj.Target.Namespace {
		return false
	}
	if obj.GetKind() == "HelmRelease" {
		rel := str(obj.Object, "spec", "releaseName")
		if rel != "" && rel != subj.HelmReleaseName() && rel != subj.Target.Name {
			return false
		}
	}
	return true
}

func fluxHistory(obj *unstructured.Unstructured, w model.Window) []model.Event {
	ref := model.Ref{Kind: obj.GetKind(), Namespace: obj.GetNamespace(), Name: obj.GetName()}
	label := strings.ToLower(obj.GetKind())
	hist, _, _ := unstructured.NestedSlice(obj.Object, "status", "history")
	var out []model.Event
	for _, item := range hist {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		ts := parseTime(str(m, "lastDeployed"))
		if !w.Contains(ts) {
			continue
		}
		rev := str(m, "chartVersion")
		if rev == "" {
			rev = str(m, "digest")
		}
		summary := label + " " + obj.GetName() + " reconciled"
		if rev != "" {
			summary += " " + shortRev(rev)
		}
		out = append(out, fluxEvent(ts, ref, summary, model.ConfidenceExact, rev))
	}
	if len(out) > 0 {
		return out
	}
	conds, _, _ := unstructured.NestedSlice(obj.Object, "status", "conditions")
	for _, item := range conds {
		m, ok := item.(map[string]any)
		if !ok || str(m, "type") != "Ready" {
			continue
		}
		ts := parseTime(str(m, "lastTransitionTime"))
		if !w.Contains(ts) {
			continue
		}
		rev := str(obj.Object, "status", "lastAppliedRevision")
		if rev == "" {
			rev = str(obj.Object, "status", "lastAttemptedRevision")
		}
		summary := label + " " + obj.GetName() + " synced"
		if rev != "" {
			summary += " " + shortRev(rev)
		}
		out = append(out, fluxEvent(ts, ref, summary, model.ConfidenceApproximate, rev))
	}
	return out
}

func fluxEvent(ts time.Time, ref model.Ref, summary string, conf model.Confidence, rev string) model.Event {
	return model.Event{
		Time:       ts,
		Source:     model.SourceGitOps,
		Kind:       model.KindGitOpsSync,
		Object:     ref,
		Summary:    summary,
		Headline:   summary,
		Confidence: conf,
		Relation:   model.RelationDependency,
		Details:    map[string]string{"revision": rev},
	}
}

func str(obj map[string]any, fields ...string) string {
	v, ok, err := unstructured.NestedString(obj, fields...)
	if err != nil || !ok {
		return ""
	}
	return v
}

func parseTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

func shortRev(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 12 && isHex(s[:12]) {
		return s[:12]
	}
	return s
}

func isHex(s string) bool {
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'f', c >= 'A' && c <= 'F':
		default:
			return false
		}
	}
	return true
}
