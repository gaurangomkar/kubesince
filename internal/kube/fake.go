package kube

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	"k8s.io/client-go/dynamic/fake"
	k8sfake "k8s.io/client-go/kubernetes/fake"
	metafake "k8s.io/client-go/metadata/fake"
)

// Bundle is the object set used to build a fake client. Metadata objects
// should be PartialObjectMetadata, without Secret or ConfigMap data.
type Bundle struct {
	Typed    []runtime.Object
	Dynamic  []runtime.Object
	Metadata []runtime.Object
}

// NewFake builds clients backed by client-go's fake clientsets.
func NewFake(namespace string, b Bundle) *Clients {
	if namespace == "" {
		namespace = "default"
	}
	scheme := Scheme()
	typed := k8sfake.NewSimpleClientset(b.Typed...)
	dyn := fake.NewSimpleDynamicClientWithCustomListKinds(scheme, OptionalListKinds(), b.Dynamic...)
	metaScheme := runtime.NewScheme()
	utilruntime.Must(metav1.AddMetaToScheme(metaScheme))
	meta := metafake.NewSimpleMetadataClient(metaScheme, b.Metadata...)
	return &Clients{
		Typed:     typed,
		Dynamic:   dyn,
		Metadata:  meta,
		Discovery: typed.Discovery(),
		Namespace: namespace,
	}
}
