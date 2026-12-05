// Package helm reads Helm release history from release Secrets.
// Only info and chart metadata are decoded. Values and manifests are dropped.
package helm

import (
	"context"
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/gaurangomkar/kubesince/internal/kube"
	"github.com/gaurangomkar/kubesince/internal/model"
	"github.com/gaurangomkar/kubesince/internal/source"
	"github.com/gaurangomkar/kubesince/internal/subject"
)

// Source reads Helm release secrets.
type Source struct{}

// New returns the helm source.
func New() *Source { return &Source{} }

// Name is the source id.
func (s *Source) Name() string { return model.SourceHelm }

// Available checks that Secrets can be listed. An empty result is still usable.
func (s *Source) Available(ctx context.Context, env *source.Env) (bool, string) {
	if env == nil || env.Clients == nil || env.Clients.Typed == nil {
		return false, "no cluster client"
	}
	_, err := env.Clients.Typed.CoreV1().Secrets(env.Namespace()).List(ctx, metav1.ListOptions{Limit: 1})
	if err != nil {
		return false, "cannot list secrets: " + kube.Short(err)
	}
	return true, ""
}

// Collect emits one event per Helm release revision in the window.
func (s *Source) Collect(ctx context.Context, env *source.Env, subj *subject.Subject, w model.Window) ([]model.Event, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if subj == nil || env == nil || env.Clients == nil || env.Clients.Typed == nil {
		return nil, nil
	}
	release := subj.HelmReleaseName()
	if release == "" {
		return nil, nil
	}
	list, err := env.Clients.Typed.CoreV1().Secrets(subj.Target.Namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		if source.Soft(err) {
			env.Warn("helm: " + kube.Short(err))
			return nil, nil
		}
		return nil, err
	}
	var out []model.Event
	for i := range list.Items {
		sec := &list.Items[i]
		if !matchesRelease(sec, release) {
			continue
		}
		doc, err := decodeRelease(sec.Data["release"])
		if err != nil {
			env.Warn(fmt.Sprintf("helm: secret %s: %s", sec.Name, kube.Short(err)))
			continue
		}
		ts := doc.Info.LastDeployed
		if ts.IsZero() {
			ts = doc.Info.FirstDeployed
		}
		if !w.Contains(ts) {
			continue
		}
		name := doc.Name
		if name == "" {
			name = release
		}
		version := doc.Version
		status := doc.Info.Status
		if status == "" {
			status = "deployed"
		}
		chart := strings.Trim(doc.Chart.Metadata.Name+"-"+doc.Chart.Metadata.Version, "-")
		summary := fmt.Sprintf("release %s rev %d %s, chart %s", name, version, status, chart)
		if doc.Chart.Metadata.AppVersion != "" {
			summary += " app " + doc.Chart.Metadata.AppVersion
		}
		out = append(out, model.Event{
			Time:       ts,
			Source:     model.SourceHelm,
			Kind:       model.KindHelmRelease,
			Object:     model.Ref{Kind: "HelmRelease", Namespace: subj.Target.Namespace, Name: name},
			Summary:    summary,
			Headline:   "Helm " + summary,
			Confidence: model.ConfidenceExact,
			// The release is the deploy of this workload, so it counts as the target.
			Relation: model.RelationTarget,
			Details: map[string]string{
				"revision":   fmt.Sprintf("%d", version),
				"chart":      chart,
				"appVersion": doc.Chart.Metadata.AppVersion,
				"status":     status,
				"secret":     sec.Name,
			},
		})
	}
	return out, nil
}

func matchesRelease(sec *corev1.Secret, release string) bool {
	if sec.Type != "helm.sh/release.v1" && !strings.HasPrefix(sec.Name, "sh.helm.release.v1.") {
		return false
	}
	if sec.Labels["name"] == release || sec.Labels["meta.helm.sh/release-name"] == release {
		return true
	}
	return strings.HasPrefix(sec.Name, "sh.helm.release.v1."+release+".v")
}
