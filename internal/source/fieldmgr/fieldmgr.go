// Package fieldmgr reports the last manager to write an object, from managedFields.
// It reads PartialObjectMetadata, so Secret data never leaves the API server.
package fieldmgr

import (
	"context"
	"fmt"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/gaurangomkar/kubesince/internal/kube"
	"github.com/gaurangomkar/kubesince/internal/model"
	"github.com/gaurangomkar/kubesince/internal/source"
	"github.com/gaurangomkar/kubesince/internal/subject"
)

// Source reads managedFields.
type Source struct{}

// New returns the field manager source.
func New() *Source { return &Source{} }

// Name is the source id.
func (s *Source) Name() string { return model.SourceFieldMgr }

// Available checks that ConfigMap metadata can be listed.
func (s *Source) Available(ctx context.Context, env *source.Env) (bool, string) {
	if env == nil || env.Clients == nil || env.Clients.Metadata == nil {
		return false, "no cluster client"
	}
	gvr := schema.GroupVersionResource{Version: "v1", Resource: "configmaps"}
	_, err := env.Clients.Metadata.Resource(gvr).Namespace(env.Namespace()).List(ctx, metav1.ListOptions{Limit: 1})
	if err != nil {
		return false, "cannot list configmap metadata: " + kube.Short(err)
	}
	return true, ""
}

// Collect emits one last-writer event per manager entry inside the window.
func (s *Source) Collect(ctx context.Context, env *source.Env, subj *subject.Subject, w model.Window) ([]model.Event, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if subj == nil || env == nil || env.Clients == nil || env.Clients.Metadata == nil {
		return nil, nil
	}
	refs := []model.Ref{subj.Target}
	refs = append(refs, subj.ConfigMaps...)
	refs = append(refs, subj.Secrets...)
	refs = append(refs, subj.PVCs...)
	refs = append(refs, subj.Services...)
	refs = append(refs, subj.HPAs...)
	refs = append(refs, subj.Ingresses...)
	var out []model.Event
	for _, ref := range refs {
		ev, err := s.forRef(ctx, env, subj, w, ref)
		if err != nil {
			return nil, err
		}
		out = append(out, ev...)
	}
	return out, nil
}

func (s *Source) forRef(ctx context.Context, env *source.Env, subj *subject.Subject, w model.Window, ref model.Ref) ([]model.Event, error) {
	gvr, ok := gvrFor(ref.Kind)
	if !ok {
		return nil, nil
	}
	obj, err := env.Clients.Metadata.Resource(gvr).Namespace(ref.Namespace).Get(ctx, ref.Name, metav1.GetOptions{})
	if err != nil {
		if source.Soft(err) {
			return nil, nil
		}
		return nil, err
	}
	values := map[string]string{}
	if env.ShowValues && ref.Kind == "ConfigMap" && env.Clients.Typed != nil {
		cm, err := env.Clients.Typed.CoreV1().ConfigMaps(ref.Namespace).Get(ctx, ref.Name, metav1.GetOptions{})
		if err == nil {
			values = cm.Data
		}
	}
	var out []model.Event
	for _, entry := range obj.ManagedFields {
		if entry.Subresource == "status" || entry.Time == nil || !w.Contains(entry.Time.Time) {
			continue
		}
		var paths []string
		if entry.FieldsV1 != nil {
			paths = withoutStatus(fieldPaths(entry.FieldsV1.Raw))
			if len(paths) == 0 {
				continue
			}
		}
		detail := describe(ref.Kind, paths, values, env.ShowValues)
		summary := "written by " + entry.Manager
		if detail != "" {
			summary = fmt.Sprintf("written by %s (%s)", entry.Manager, detail)
		}
		headline := fmt.Sprintf("%s %s %s", ref.Kind, ref.Name, summary)
		out = append(out, model.Event{
			Time:       entry.Time.Time,
			Source:     model.SourceFieldMgr,
			Kind:       model.KindConfigWrite,
			Object:     ref,
			Summary:    summary,
			Headline:   headline,
			Confidence: model.ConfidenceLastWriter,
			Relation:   subj.Relation(ref.Kind, ref.Namespace, ref.Name),
			Details: map[string]string{
				"manager": entry.Manager,
				"fields":  strings.Join(paths, ","),
			},
		})
	}
	return out, nil
}

func describe(kind string, paths []string, values map[string]string, show bool) string {
	keys := dataKeys(paths)
	if len(keys) > 0 {
		return keyPhrase(kind, keys, values, show)
	}
	if len(paths) == 0 {
		return ""
	}
	shown := paths
	if len(shown) > 4 {
		shown = shown[:4]
	}
	return "fields " + strings.Join(shown, ", ")
}

func keyPhrase(kind string, keys []string, values map[string]string, show bool) string {
	word := "key"
	if len(keys) != 1 {
		word = "keys"
	}
	if show && kind == "ConfigMap" {
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			if v, ok := values[k]; ok && v != "" {
				parts = append(parts, fmt.Sprintf("%s (%s)", k, model.Truncate(v, 40)))
				continue
			}
			parts = append(parts, k)
		}
		return word + " " + strings.Join(parts, ", ")
	}
	if kind == "Secret" {
		return word + " " + strings.Join(keys, ", ")
	}
	return word + " " + strings.Join(keys, ", ")
}

func gvrFor(kind string) (schema.GroupVersionResource, bool) {
	switch kind {
	case "ConfigMap":
		return schema.GroupVersionResource{Version: "v1", Resource: "configmaps"}, true
	case "Secret":
		return schema.GroupVersionResource{Version: "v1", Resource: "secrets"}, true
	case "PersistentVolumeClaim":
		return schema.GroupVersionResource{Version: "v1", Resource: "persistentvolumeclaims"}, true
	case "Service":
		return schema.GroupVersionResource{Version: "v1", Resource: "services"}, true
	case "Deployment":
		return schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}, true
	case "StatefulSet":
		return schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "statefulsets"}, true
	case "DaemonSet":
		return schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "daemonsets"}, true
	case "HorizontalPodAutoscaler":
		return schema.GroupVersionResource{Group: "autoscaling", Version: "v2", Resource: "horizontalpodautoscalers"}, true
	case "Ingress":
		return schema.GroupVersionResource{Group: "networking.k8s.io", Version: "v1", Resource: "ingresses"}, true
	default:
		return schema.GroupVersionResource{}, false
	}
}
