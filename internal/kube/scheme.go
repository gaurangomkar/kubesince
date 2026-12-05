package kube

import (
	appsv1 "k8s.io/api/apps/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	corev1 "k8s.io/api/core/v1"
	eventsv1 "k8s.io/api/events/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
)

// GVRs for optional CRDs. The tool talks to them through the dynamic client.
var (
	ApplicationGVR        = schema.GroupVersionResource{Group: "argoproj.io", Version: "v1alpha1", Resource: "applications"}
	KustomizationGVR      = schema.GroupVersionResource{Group: "kustomize.toolkit.fluxcd.io", Version: "v1", Resource: "kustomizations"}
	HelmReleaseV2GVR      = schema.GroupVersionResource{Group: "helm.toolkit.fluxcd.io", Version: "v2", Resource: "helmreleases"}
	HelmReleaseV2Beta2GVR = schema.GroupVersionResource{Group: "helm.toolkit.fluxcd.io", Version: "v2beta2", Resource: "helmreleases"}
	HelmReleaseV2Beta1GVR = schema.GroupVersionResource{Group: "helm.toolkit.fluxcd.io", Version: "v2beta1", Resource: "helmreleases"}
)

// Scheme has the built-in kinds the typed client and the scenario loader share.
func Scheme() *runtime.Scheme {
	s := runtime.NewScheme()
	utilruntime.Must(corev1.AddToScheme(s))
	utilruntime.Must(appsv1.AddToScheme(s))
	utilruntime.Must(autoscalingv2.AddToScheme(s))
	utilruntime.Must(networkingv1.AddToScheme(s))
	utilruntime.Must(eventsv1.AddToScheme(s))
	return s
}

// OptionalListKinds maps CRD resources to the list kind the fake dynamic client needs.
func OptionalListKinds() map[schema.GroupVersionResource]string {
	return map[schema.GroupVersionResource]string{
		ApplicationGVR:        "ApplicationList",
		KustomizationGVR:      "KustomizationList",
		HelmReleaseV2GVR:      "HelmReleaseList",
		HelmReleaseV2Beta2GVR: "HelmReleaseList",
		HelmReleaseV2Beta1GVR: "HelmReleaseList",
	}
}
