package subject

import (
	"context"
	"errors"
	"fmt"
	"sort"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"

	"github.com/gaurangomkar/kubesince/internal/kube"
	"github.com/gaurangomkar/kubesince/internal/model"
)

// ErrNotFound means the named workload is not in the namespace.
var ErrNotFound = errors.New("target not found")

// Resolve finds the workload and the objects its pod spec points at.
func Resolve(ctx context.Context, c *kube.Clients, namespace string, target Target) (*Subject, error) {
	if c == nil || c.Typed == nil {
		return nil, fmt.Errorf("no cluster client")
	}
	if namespace == "" {
		namespace = c.Namespace
	}
	if namespace == "" {
		namespace = "default"
	}
	switch target.Kind {
	case "Deployment":
		return resolveDeployment(ctx, c, namespace, target.Name)
	case "StatefulSet":
		return resolveStatefulSet(ctx, c, namespace, target.Name)
	case "DaemonSet":
		return resolveDaemonSet(ctx, c, namespace, target.Name)
	case "":
		s, err := resolveDeployment(ctx, c, namespace, target.Name)
		if err == nil || !errors.Is(err, ErrNotFound) {
			return s, err
		}
		s, err = resolveStatefulSet(ctx, c, namespace, target.Name)
		if err == nil || !errors.Is(err, ErrNotFound) {
			return s, err
		}
		return resolveDaemonSet(ctx, c, namespace, target.Name)
	default:
		return nil, fmt.Errorf("unsupported kind %q", target.Kind)
	}
}

func resolveDeployment(ctx context.Context, c *kube.Clients, ns, name string) (*Subject, error) {
	obj, err := c.Typed.AppsV1().Deployments(ns).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			return nil, fmt.Errorf("%w: deployment/%s/%s", ErrNotFound, ns, name)
		}
		return nil, err
	}
	return finish(ctx, c, ns, "Deployment", obj.Name, obj.Labels, obj.Annotations, obj.Spec.Selector, obj.Spec.Template)
}

func resolveStatefulSet(ctx context.Context, c *kube.Clients, ns, name string) (*Subject, error) {
	obj, err := c.Typed.AppsV1().StatefulSets(ns).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			return nil, fmt.Errorf("%w: statefulset/%s/%s", ErrNotFound, ns, name)
		}
		return nil, err
	}
	return finish(ctx, c, ns, "StatefulSet", obj.Name, obj.Labels, obj.Annotations, obj.Spec.Selector, obj.Spec.Template)
}

func resolveDaemonSet(ctx context.Context, c *kube.Clients, ns, name string) (*Subject, error) {
	obj, err := c.Typed.AppsV1().DaemonSets(ns).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			return nil, fmt.Errorf("%w: daemonset/%s/%s", ErrNotFound, ns, name)
		}
		return nil, err
	}
	return finish(ctx, c, ns, "DaemonSet", obj.Name, obj.Labels, obj.Annotations, obj.Spec.Selector, obj.Spec.Template)
}

func finish(ctx context.Context, c *kube.Clients, ns, kind, name string, lbl, ann map[string]string, sel *metav1.LabelSelector, tmpl corev1.PodTemplateSpec) (*Subject, error) {
	selector := labels.Nothing()
	if sel != nil {
		parsed, err := metav1.LabelSelectorAsSelector(sel)
		if err != nil {
			return nil, fmt.Errorf("selector: %w", err)
		}
		selector = parsed
	}
	cms, secs, pvcs := refsFromTemplate(ns, tmpl)
	pods, err := listPods(ctx, c, ns, selector)
	if err != nil {
		return nil, err
	}
	svcs, err := listServices(ctx, c, ns, tmpl.Labels)
	if err != nil {
		return nil, err
	}
	ings, err := listIngresses(ctx, c, ns, svcs)
	if err != nil {
		return nil, err
	}
	hpas, err := listHPAs(ctx, c, ns, kind, name)
	if err != nil {
		return nil, err
	}
	s := &Subject{
		Target:      model.Ref{Kind: kind, Namespace: ns, Name: name},
		Labels:      lbl,
		Annotations: ann,
		Selector:    selector,
		Template:    tmpl,
		Images:      imagesFrom(tmpl),
		Pods:        pods,
		ConfigMaps:  cms,
		Secrets:     secs,
		PVCs:        pvcs,
		Services:    svcs,
		HPAs:        hpas,
		Ingresses:   ings,
		Nodes:       nodeNames(pods),
	}
	return s, nil
}

func listPods(ctx context.Context, c *kube.Clients, ns string, sel labels.Selector) ([]corev1.Pod, error) {
	opts := metav1.ListOptions{}
	if sel != nil && !sel.Empty() {
		opts.LabelSelector = sel.String()
	}
	if sel == nil || sel.Empty() {
		return nil, nil
	}
	list, err := c.Typed.CoreV1().Pods(ns).List(ctx, opts)
	if err != nil {
		return nil, err
	}
	return list.Items, nil
}

func listServices(ctx context.Context, c *kube.Clients, ns string, podLabels map[string]string) ([]model.Ref, error) {
	list, err := c.Typed.CoreV1().Services(ns).List(ctx, metav1.ListOptions{})
	if err != nil {
		if apierrors.IsForbidden(err) || apierrors.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []model.Ref
	for i := range list.Items {
		svc := &list.Items[i]
		if !selectorMatches(svc.Spec.Selector, podLabels) {
			continue
		}
		out = append(out, model.Ref{Kind: "Service", Namespace: ns, Name: svc.Name})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func listIngresses(ctx context.Context, c *kube.Clients, ns string, svcs []model.Ref) ([]model.Ref, error) {
	if len(svcs) == 0 {
		return nil, nil
	}
	names := map[string]struct{}{}
	for _, s := range svcs {
		names[s.Name] = struct{}{}
	}
	list, err := c.Typed.NetworkingV1().Ingresses(ns).List(ctx, metav1.ListOptions{})
	if err != nil {
		if apierrors.IsForbidden(err) || apierrors.IsNotFound(err) || kube.IsMissing(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []model.Ref
	for i := range list.Items {
		ing := &list.Items[i]
		if ingressUses(ing, names) {
			out = append(out, model.Ref{Kind: "Ingress", Namespace: ns, Name: ing.Name})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func ingressUses(ing *networkingv1.Ingress, names map[string]struct{}) bool {
	if ing.Spec.DefaultBackend != nil && ing.Spec.DefaultBackend.Service != nil {
		if _, ok := names[ing.Spec.DefaultBackend.Service.Name]; ok {
			return true
		}
	}
	for _, rule := range ing.Spec.Rules {
		if rule.HTTP == nil {
			continue
		}
		for _, p := range rule.HTTP.Paths {
			if p.Backend.Service != nil {
				if _, ok := names[p.Backend.Service.Name]; ok {
					return true
				}
			}
		}
	}
	return false
}

func listHPAs(ctx context.Context, c *kube.Clients, ns, kind, name string) ([]model.Ref, error) {
	list, err := c.Typed.AutoscalingV2().HorizontalPodAutoscalers(ns).List(ctx, metav1.ListOptions{})
	if err != nil {
		if apierrors.IsForbidden(err) || apierrors.IsNotFound(err) || kube.IsMissing(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []model.Ref
	for i := range list.Items {
		h := &list.Items[i]
		if h.Spec.ScaleTargetRef.Name != name {
			continue
		}
		if h.Spec.ScaleTargetRef.Kind != "" && h.Spec.ScaleTargetRef.Kind != kind {
			continue
		}
		out = append(out, model.Ref{Kind: "HorizontalPodAutoscaler", Namespace: ns, Name: h.Name})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func nodeNames(pods []corev1.Pod) []string {
	seen := map[string]struct{}{}
	var out []string
	for i := range pods {
		n := pods[i].Spec.NodeName
		if n == "" {
			continue
		}
		if _, ok := seen[n]; ok {
			continue
		}
		seen[n] = struct{}{}
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}
