// Package kube builds read-only clients and the fakes the tests use.
package kube

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/metadata"
	"k8s.io/client-go/tools/clientcmd"
)

// Clients is the set of read-only clients a source is allowed to use.
type Clients struct {
	Typed     kubernetes.Interface
	Dynamic   dynamic.Interface
	Metadata  metadata.Interface
	Discovery discovery.DiscoveryInterface
	Namespace string
}

// New loads a kubeconfig and wraps the transport so anything but GET is refused.
func New(contextName, namespace string) (*Clients, error) {
	loading := clientcmd.NewDefaultClientConfigLoadingRules()
	overrides := &clientcmd.ConfigOverrides{}
	if contextName != "" {
		overrides.CurrentContext = contextName
	}
	if namespace != "" {
		overrides.Context.Namespace = namespace
	}
	cfg := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(loading, overrides)
	restCfg, err := cfg.ClientConfig()
	if err != nil {
		return nil, fmt.Errorf("load kubeconfig: %w", err)
	}
	restCfg.UserAgent = "kubesince"
	restCfg.Timeout = 30 * time.Second
	restCfg.Wrap(func(rt http.RoundTripper) http.RoundTripper {
		return guard{base: rt}
	})

	typed, err := kubernetes.NewForConfig(restCfg)
	if err != nil {
		return nil, fmt.Errorf("kubernetes client: %w", err)
	}
	dyn, err := dynamic.NewForConfig(restCfg)
	if err != nil {
		return nil, fmt.Errorf("dynamic client: %w", err)
	}
	meta, err := metadata.NewForConfig(restCfg)
	if err != nil {
		return nil, fmt.Errorf("metadata client: %w", err)
	}
	ns, _, err := cfg.Namespace()
	if err != nil {
		return nil, fmt.Errorf("default namespace: %w", err)
	}
	if namespace != "" {
		ns = namespace
	}
	if ns == "" {
		ns = "default"
	}
	return &Clients{
		Typed:     typed,
		Dynamic:   dyn,
		Metadata:  meta,
		Discovery: typed.Discovery(),
		Namespace: ns,
	}, nil
}

// Short renders an API error as one line, safe to print next to a source name.
func Short(err error) string {
	if err == nil {
		return ""
	}
	s := err.Error()
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.Join(strings.Fields(s), " ")
	const max = 180
	if len(s) > max {
		s = s[:max] + "..."
	}
	return s
}

// IsMissing reports errors that mean "this optional API is not here".
func IsMissing(err error) bool {
	if err == nil {
		return false
	}
	if meta.IsNoMatchError(err) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "the server could not find the requested resource") ||
		strings.Contains(msg, "no matches for") ||
		strings.Contains(msg, "could not find the requested resource")
}

// guard refuses every verb except GET and HEAD, and refuses watches.
type guard struct {
	base http.RoundTripper
}

func (g guard) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		return nil, fmt.Errorf("kubesince is read-only and refused a %s request to %s", req.Method, req.URL.Path)
	}
	if req.URL.Query().Get("watch") == "true" {
		return nil, fmt.Errorf("kubesince does not watch resources")
	}
	return g.base.RoundTrip(req)
}
