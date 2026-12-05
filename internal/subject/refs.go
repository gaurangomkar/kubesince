package subject

import (
	"sort"

	corev1 "k8s.io/api/core/v1"

	"github.com/gaurangomkar/kubesince/internal/model"
)

func refsFromTemplate(ns string, t corev1.PodTemplateSpec) (cms, secs, pvcs []model.Ref) {
	cmNames := map[string]struct{}{}
	secNames := map[string]struct{}{}
	pvcNames := map[string]struct{}{}
	walk := func(env []corev1.EnvVar, envFrom []corev1.EnvFromSource) {
		for _, e := range env {
			if e.ValueFrom == nil {
				continue
			}
			if e.ValueFrom.ConfigMapKeyRef != nil && e.ValueFrom.ConfigMapKeyRef.Name != "" {
				cmNames[e.ValueFrom.ConfigMapKeyRef.Name] = struct{}{}
			}
			if e.ValueFrom.SecretKeyRef != nil && e.ValueFrom.SecretKeyRef.Name != "" {
				secNames[e.ValueFrom.SecretKeyRef.Name] = struct{}{}
			}
		}
		for _, f := range envFrom {
			if f.ConfigMapRef != nil && f.ConfigMapRef.Name != "" {
				cmNames[f.ConfigMapRef.Name] = struct{}{}
			}
			if f.SecretRef != nil && f.SecretRef.Name != "" {
				secNames[f.SecretRef.Name] = struct{}{}
			}
		}
	}
	for _, c := range t.Spec.InitContainers {
		walk(c.Env, c.EnvFrom)
	}
	for _, c := range t.Spec.Containers {
		walk(c.Env, c.EnvFrom)
	}
	for _, c := range t.Spec.EphemeralContainers {
		walk(c.Env, c.EnvFrom)
	}
	for _, v := range t.Spec.Volumes {
		if v.ConfigMap != nil && v.ConfigMap.Name != "" {
			cmNames[v.ConfigMap.Name] = struct{}{}
		}
		if v.Secret != nil && v.Secret.SecretName != "" {
			secNames[v.Secret.SecretName] = struct{}{}
		}
		if v.PersistentVolumeClaim != nil && v.PersistentVolumeClaim.ClaimName != "" {
			pvcNames[v.PersistentVolumeClaim.ClaimName] = struct{}{}
		}
		if v.Projected == nil {
			continue
		}
		for _, src := range v.Projected.Sources {
			if src.ConfigMap != nil && src.ConfigMap.Name != "" {
				cmNames[src.ConfigMap.Name] = struct{}{}
			}
			if src.Secret != nil && src.Secret.Name != "" {
				secNames[src.Secret.Name] = struct{}{}
			}
		}
	}
	return namesToRefs("ConfigMap", ns, cmNames), namesToRefs("Secret", ns, secNames), namesToRefs("PersistentVolumeClaim", ns, pvcNames)
}

func namesToRefs(kind, ns string, names map[string]struct{}) []model.Ref {
	if len(names) == 0 {
		return nil
	}
	keys := make([]string, 0, len(names))
	for n := range names {
		keys = append(keys, n)
	}
	sort.Strings(keys)
	out := make([]model.Ref, 0, len(keys))
	for _, n := range keys {
		out = append(out, model.Ref{Kind: kind, Namespace: ns, Name: n})
	}
	return out
}

func imagesFrom(t corev1.PodTemplateSpec) []string {
	var out []string
	seen := map[string]struct{}{}
	add := func(img string) {
		if img == "" {
			return
		}
		if _, ok := seen[img]; ok {
			return
		}
		seen[img] = struct{}{}
		out = append(out, img)
	}
	for _, c := range t.Spec.InitContainers {
		add(c.Image)
	}
	for _, c := range t.Spec.Containers {
		add(c.Image)
	}
	return out
}

func selectorMatches(sel, lbl map[string]string) bool {
	if len(sel) == 0 {
		return false
	}
	for k, v := range sel {
		if lbl[k] != v {
			return false
		}
	}
	return true
}
