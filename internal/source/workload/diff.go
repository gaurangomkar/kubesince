package workload

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"

	corev1 "k8s.io/api/core/v1"

	"github.com/gaurangomkar/kubesince/internal/model"
)

const (
	hashLabel   = "pod-template-hash"
	restartAnno = "kubectl.kubernetes.io/restartedAt"
)

type diffResult struct {
	Keys  []string
	Parts []string
}

func (d diffResult) Text() string    { return strings.Join(d.Parts, ", ") }
func (d diffResult) Changes() string { return strings.Join(d.Keys, ",") }

func diffTemplates(prev *corev1.PodTemplateSpec, next corev1.PodTemplateSpec, showValues bool) diffResult {
	if prev == nil {
		return createdDiff(next)
	}
	if reflect.DeepEqual(clean(*prev), clean(next)) {
		ignored := ignoredChanges(*prev, next)
		if len(ignored) == 0 {
			ignored = []string{hashLabel}
		}
		return diffResult{Keys: ignored, Parts: []string{"restarted (rollout restart)"}}
	}
	res := semanticDiff(*prev, next, showValues)
	if len(res.Keys) == 0 {
		return diffResult{Keys: []string{"spec"}, Parts: []string{"pod spec changed"}}
	}
	return res
}

func createdDiff(next corev1.PodTemplateSpec) diffResult {
	var parts []string
	keys := []string{"created"}
	for _, c := range next.Spec.InitContainers {
		if c.Image != "" {
			parts = append(parts, fmt.Sprintf("created image init %s:%s", c.Name, imageTag(c.Image)))
		}
	}
	for _, c := range next.Spec.Containers {
		if c.Image != "" {
			parts = append(parts, fmt.Sprintf("created image %s:%s", c.Name, imageTag(c.Image)))
		}
	}
	if len(parts) == 0 {
		parts = []string{"created"}
	} else {
		keys = append(keys, "image")
	}
	return diffResult{Keys: keys, Parts: parts}
}

func semanticDiff(prev, next corev1.PodTemplateSpec, showValues bool) diffResult {
	var res diffResult
	add := func(key string, parts ...string) {
		if len(parts) == 0 {
			return
		}
		if !contains(res.Keys, key) {
			res.Keys = append(res.Keys, key)
		}
		res.Parts = append(res.Parts, parts...)
	}
	add("image", diffContainerImages("init ", prev.Spec.InitContainers, next.Spec.InitContainers)...)
	add("image", diffContainerImages("", prev.Spec.Containers, next.Spec.Containers)...)
	add("command", diffCommands("init ", prev.Spec.InitContainers, next.Spec.InitContainers, showValues)...)
	add("command", diffCommands("", prev.Spec.Containers, next.Spec.Containers, showValues)...)
	add("args", diffArgs("init ", prev.Spec.InitContainers, next.Spec.InitContainers, showValues)...)
	add("args", diffArgs("", prev.Spec.Containers, next.Spec.Containers, showValues)...)
	add("resources", diffResources("init ", prev.Spec.InitContainers, next.Spec.InitContainers)...)
	add("resources", diffResources("", prev.Spec.Containers, next.Spec.Containers)...)
	add("probes", diffProbes("init ", prev.Spec.InitContainers, next.Spec.InitContainers)...)
	add("probes", diffProbes("", prev.Spec.Containers, next.Spec.Containers)...)
	add("env", diffEnv("init ", prev.Spec.InitContainers, next.Spec.InitContainers, showValues)...)
	add("env", diffEnv("", prev.Spec.Containers, next.Spec.Containers, showValues)...)

	pc, ps, pp := refNames(prev)
	nc, ns, np := refNames(next)
	if phrase, ok := setPhrase("configmap", pc, nc); ok {
		add("configmap", phrase)
	}
	if phrase, ok := setPhrase("secret", ps, ns); ok {
		add("secret", phrase)
	}
	if phrase, ok := setPhrase("pvc", pp, np); ok {
		add("pvc", phrase)
	}
	return res
}

func diffContainerImages(prefix string, prev, next []corev1.Container) []string {
	pm, nm, names := indexContainers(prev, next)
	var parts []string
	for _, name := range names {
		o, ook := pm[name]
		n, nok := nm[name]
		label := prefix + name
		switch {
		case ook && !nok:
			parts = append(parts, "container "+label+" removed")
		case !ook && nok:
			parts = append(parts, imagePhrase(label, "", n.Image))
		case o.Image != n.Image:
			parts = append(parts, imagePhrase(label, o.Image, n.Image))
		}
	}
	return parts
}

func diffCommands(prefix string, prev, next []corev1.Container, show bool) []string {
	return diffStringSlice(prefix, prev, next, show, "command", func(c corev1.Container) []string { return c.Command })
}

func diffArgs(prefix string, prev, next []corev1.Container, show bool) []string {
	return diffStringSlice(prefix, prev, next, show, "args", func(c corev1.Container) []string { return c.Args })
}

func diffStringSlice(prefix string, prev, next []corev1.Container, show bool, word string, get func(corev1.Container) []string) []string {
	pm, nm, names := indexContainers(prev, next)
	var parts []string
	for _, name := range names {
		o, ook := pm[name]
		n, nok := nm[name]
		if !ook || !nok {
			continue
		}
		if reflect.DeepEqual(get(o), get(n)) {
			continue
		}
		if show {
			parts = append(parts, fmt.Sprintf("%s %s %q -> %q", word, prefix+name, truncJoin(get(o)), truncJoin(get(n))))
		} else {
			parts = append(parts, word+" "+prefix+name+" changed")
		}
	}
	return parts
}

func diffResources(prefix string, prev, next []corev1.Container) []string {
	pm, nm, names := indexContainers(prev, next)
	var parts []string
	for _, name := range names {
		o, ook := pm[name]
		n, nok := nm[name]
		if !ook || !nok {
			continue
		}
		if reflect.DeepEqual(o.Resources, n.Resources) {
			continue
		}
		parts = append(parts, resourcePhrase(prefix+name, o.Resources, n.Resources))
	}
	return parts
}

func resourcePhrase(name string, prev, next corev1.ResourceRequirements) string {
	var bits []string
	bits = append(bits, qtyBits("request", prev.Requests, next.Requests)...)
	bits = append(bits, qtyBits("limit", prev.Limits, next.Limits)...)
	if len(bits) == 0 {
		return "resources " + name + " changed"
	}
	phrase := "resources " + name + " " + strings.Join(bits, ", ")
	if len(phrase) > 120 {
		return "resources " + name + " changed"
	}
	return phrase
}

func qtyBits(title string, prev, next corev1.ResourceList) []string {
	names := map[corev1.ResourceName]struct{}{}
	for k := range prev {
		names[k] = struct{}{}
	}
	for k := range next {
		names[k] = struct{}{}
	}
	keys := make([]string, 0, len(names))
	for k := range names {
		keys = append(keys, string(k))
	}
	sort.Strings(keys)
	var bits []string
	for _, k := range keys {
		rn := corev1.ResourceName(k)
		av, aok := prev[rn]
		bv, bok := next[rn]
		if aok && bok && av.Equal(bv) {
			continue
		}
		as, bs := "none", "none"
		if aok {
			as = av.String()
		}
		if bok {
			bs = bv.String()
		}
		if as == bs {
			continue
		}
		bits = append(bits, fmt.Sprintf("%s %s %s -> %s", title, k, as, bs))
	}
	return bits
}

func diffProbes(prefix string, prev, next []corev1.Container) []string {
	pm, nm, names := indexContainers(prev, next)
	var parts []string
	for _, name := range names {
		o, ook := pm[name]
		n, nok := nm[name]
		if !ook || !nok {
			continue
		}
		label := prefix + name
		if !reflect.DeepEqual(o.LivenessProbe, n.LivenessProbe) {
			parts = append(parts, "liveness probe "+label+" changed")
		}
		if !reflect.DeepEqual(o.ReadinessProbe, n.ReadinessProbe) {
			parts = append(parts, "readiness probe "+label+" changed")
		}
		if !reflect.DeepEqual(o.StartupProbe, n.StartupProbe) {
			parts = append(parts, "startup probe "+label+" changed")
		}
	}
	return parts
}

func diffEnv(prefix string, prev, next []corev1.Container, show bool) []string {
	pm, nm, names := indexContainers(prev, next)
	var parts []string
	for _, name := range names {
		o, ook := pm[name]
		n, nok := nm[name]
		if !ook || !nok {
			continue
		}
		parts = append(parts, envParts(prefix+name, o.Env, n.Env, show)...)
	}
	return parts
}

func envParts(container string, prev, next []corev1.EnvVar, show bool) []string {
	pm := map[string]corev1.EnvVar{}
	nm := map[string]corev1.EnvVar{}
	seen := map[string]struct{}{}
	var names []string
	for _, e := range prev {
		pm[e.Name] = e
		if _, ok := seen[e.Name]; !ok {
			names = append(names, e.Name)
			seen[e.Name] = struct{}{}
		}
	}
	for _, e := range next {
		nm[e.Name] = e
		if _, ok := seen[e.Name]; !ok {
			names = append(names, e.Name)
			seen[e.Name] = struct{}{}
		}
	}
	sort.Strings(names)
	var parts []string
	for _, n := range names {
		o, ook := pm[n]
		nv, nok := nm[n]
		switch {
		case ook && !nok:
			parts = append(parts, fmt.Sprintf("env %s removed (%s)", n, container))
		case !ook && nok:
			parts = append(parts, fmt.Sprintf("env %s added (%s)", n, container))
		default:
			if reflect.DeepEqual(o.Value, nv.Value) && reflect.DeepEqual(o.ValueFrom, nv.ValueFrom) {
				continue
			}
			if show && o.ValueFrom == nil && nv.ValueFrom == nil {
				parts = append(parts, fmt.Sprintf("env %s %q -> %q", n, model.Truncate(o.Value, 40), model.Truncate(nv.Value, 40)))
			} else {
				parts = append(parts, "env "+n+" changed")
			}
		}
	}
	return parts
}

func indexContainers(prev, next []corev1.Container) (map[string]corev1.Container, map[string]corev1.Container, []string) {
	pm := map[string]corev1.Container{}
	nm := map[string]corev1.Container{}
	seen := map[string]struct{}{}
	var names []string
	for _, c := range prev {
		pm[c.Name] = c
		if _, ok := seen[c.Name]; !ok {
			names = append(names, c.Name)
			seen[c.Name] = struct{}{}
		}
	}
	for _, c := range next {
		nm[c.Name] = c
		if _, ok := seen[c.Name]; !ok {
			names = append(names, c.Name)
			seen[c.Name] = struct{}{}
		}
	}
	sort.Strings(names)
	return pm, nm, names
}

func refNames(t corev1.PodTemplateSpec) (cms, secs, pvcs []string) {
	cm := map[string]struct{}{}
	sec := map[string]struct{}{}
	pvc := map[string]struct{}{}
	note := func(env []corev1.EnvVar, from []corev1.EnvFromSource) {
		for _, e := range env {
			if e.ValueFrom == nil {
				continue
			}
			if e.ValueFrom.ConfigMapKeyRef != nil {
				cm[e.ValueFrom.ConfigMapKeyRef.Name] = struct{}{}
			}
			if e.ValueFrom.SecretKeyRef != nil {
				sec[e.ValueFrom.SecretKeyRef.Name] = struct{}{}
			}
		}
		for _, f := range from {
			if f.ConfigMapRef != nil {
				cm[f.ConfigMapRef.Name] = struct{}{}
			}
			if f.SecretRef != nil {
				sec[f.SecretRef.Name] = struct{}{}
			}
		}
	}
	for _, c := range t.Spec.Containers {
		note(c.Env, c.EnvFrom)
	}
	for _, c := range t.Spec.InitContainers {
		note(c.Env, c.EnvFrom)
	}
	for _, v := range t.Spec.Volumes {
		if v.ConfigMap != nil {
			cm[v.ConfigMap.Name] = struct{}{}
		}
		if v.Secret != nil {
			sec[v.Secret.SecretName] = struct{}{}
		}
		if v.PersistentVolumeClaim != nil {
			pvc[v.PersistentVolumeClaim.ClaimName] = struct{}{}
		}
		if v.Projected != nil {
			for _, src := range v.Projected.Sources {
				if src.ConfigMap != nil {
					cm[src.ConfigMap.Name] = struct{}{}
				}
				if src.Secret != nil {
					sec[src.Secret.Name] = struct{}{}
				}
			}
		}
	}
	return setKeys(cm), setKeys(sec), setKeys(pvc)
}

func setKeys(m map[string]struct{}) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		if k == "" {
			continue
		}
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func setPhrase(title string, prev, next []string) (string, bool) {
	if reflect.DeepEqual(prev, next) {
		return "", false
	}
	switch {
	case len(prev) == 0:
		return fmt.Sprintf("%s %s added", title, strings.Join(next, ",")), true
	case len(next) == 0:
		return fmt.Sprintf("%s %s removed", title, strings.Join(prev, ",")), true
	default:
		return fmt.Sprintf("%s %s -> %s", title, strings.Join(prev, ","), strings.Join(next, ",")), true
	}
}

func ignoredChanges(prev, next corev1.PodTemplateSpec) []string {
	var out []string
	if label(prev, hashLabel) != label(next, hashLabel) {
		out = append(out, hashLabel)
	}
	if anno(prev, restartAnno) != anno(next, restartAnno) {
		out = append(out, restartAnno)
	}
	return out
}

func label(t corev1.PodTemplateSpec, k string) string {
	if t.Labels == nil {
		return ""
	}
	return t.Labels[k]
}

func anno(t corev1.PodTemplateSpec, k string) string {
	if t.Annotations == nil {
		return ""
	}
	return t.Annotations[k]
}

func clean(t corev1.PodTemplateSpec) corev1.PodTemplateSpec {
	c := t.DeepCopy()
	if c.Labels != nil {
		delete(c.Labels, hashLabel)
		if len(c.Labels) == 0 {
			c.Labels = nil
		}
	}
	if c.Annotations != nil {
		delete(c.Annotations, restartAnno)
		if len(c.Annotations) == 0 {
			c.Annotations = nil
		}
	}
	return *c
}

func templateID(t corev1.PodTemplateSpec) string {
	b, err := json.Marshal(clean(t))
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

func imagePhrase(container, oldImg, newImg string) string {
	if oldImg == "" {
		return fmt.Sprintf("image %s:%s", container, imageTag(newImg))
	}
	oldName, oldTag := splitImage(oldImg)
	newName, newTag := splitImage(newImg)
	if oldName == newName && oldTag != "" && newTag != "" && oldTag != newTag {
		return fmt.Sprintf("image %s %s -> %s", container, oldTag, newTag)
	}
	if oldImg == newImg {
		return ""
	}
	return fmt.Sprintf("image %s %s -> %s", container, oldImg, newImg)
}

func imageTag(img string) string {
	_, tag := splitImage(img)
	if tag == "" {
		return img
	}
	return tag
}

func splitImage(img string) (name, tag string) {
	if i := strings.Index(img, "@"); i >= 0 {
		img = img[:i]
	}
	slash := strings.LastIndex(img, "/")
	rest := img
	prefix := ""
	if slash >= 0 {
		prefix = img[:slash+1]
		rest = img[slash+1:]
	}
	colon := strings.LastIndex(rest, ":")
	if colon < 0 {
		return img, "latest"
	}
	return prefix + rest[:colon], rest[colon+1:]
}

func truncJoin(parts []string) string {
	return model.Truncate(strings.Join(parts, " "), 80)
}

func contains(ss []string, s string) bool {
	for _, v := range ss {
		if v == s {
			return true
		}
	}
	return false
}

func hasKey(changes, key string) bool {
	for _, p := range strings.Split(changes, ",") {
		if strings.TrimSpace(p) == key {
			return true
		}
	}
	return false
}
