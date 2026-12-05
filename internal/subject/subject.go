package subject

import (
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/labels"

	"github.com/gaurangomkar/kubesince/internal/model"
)

// Subject is the workload under investigation and the objects tied to it.
type Subject struct {
	Target      model.Ref
	Labels      map[string]string
	Annotations map[string]string
	Selector    labels.Selector
	Template    corev1.PodTemplateSpec
	Images      []string
	Pods        []corev1.Pod
	ConfigMaps  []model.Ref
	Secrets     []model.Ref
	PVCs        []model.Ref
	Services    []model.Ref
	HPAs        []model.Ref
	Ingresses   []model.Ref
	Nodes       []string
}

// HelmReleaseName reads the labels Helm and Helm itself's adopters set.
func (s *Subject) HelmReleaseName() string {
	if s == nil {
		return ""
	}
	for _, m := range []map[string]string{s.Labels, s.Template.Labels} {
		if m == nil {
			continue
		}
		if v := m["meta.helm.sh/release-name"]; v != "" {
			return v
		}
	}
	for _, m := range []map[string]string{s.Labels, s.Template.Labels} {
		if m == nil {
			continue
		}
		if v := m["app.kubernetes.io/instance"]; v != "" {
			return v
		}
	}
	return ""
}

// Relation classifies an object against this subject.
// Pods of the workload count as the target. Referenced objects are dependencies.
func (s *Subject) Relation(kind, namespace, name string) model.Relation {
	if s == nil {
		return model.RelationCluster
	}
	if strings.EqualFold(kind, s.Target.Kind) && namespace == s.Target.Namespace && name == s.Target.Name {
		return model.RelationTarget
	}
	if strings.EqualFold(kind, "Pod") {
		for i := range s.Pods {
			if s.Pods[i].Namespace == namespace && s.Pods[i].Name == name {
				return model.RelationTarget
			}
		}
	}
	if strings.EqualFold(kind, "Node") {
		for _, n := range s.Nodes {
			if n == name {
				return model.RelationDependency
			}
		}
	}
	for _, r := range s.dependencies() {
		if strings.EqualFold(r.Kind, kind) && r.Namespace == namespace && r.Name == name {
			return model.RelationDependency
		}
	}
	if namespace != "" && namespace == s.Target.Namespace {
		return model.RelationSameNamespace
	}
	return model.RelationCluster
}

func (s *Subject) dependencies() []model.Ref {
	out := make([]model.Ref, 0, len(s.ConfigMaps)+len(s.Secrets)+len(s.PVCs)+len(s.Services)+len(s.HPAs)+len(s.Ingresses))
	out = append(out, s.ConfigMaps...)
	out = append(out, s.Secrets...)
	out = append(out, s.PVCs...)
	out = append(out, s.Services...)
	out = append(out, s.HPAs...)
	out = append(out, s.Ingresses...)
	return out
}
