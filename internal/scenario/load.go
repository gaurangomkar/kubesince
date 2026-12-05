// Package scenario loads YAML fixtures used by the golden tests.
package scenario

import (
	"bytes"
	"fmt"
	"os"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/yaml"

	"github.com/gaurangomkar/kubesince/internal/kube"
)

// Scenario is one incident fixture.
type Scenario struct {
	Name         string   `json:"name"`
	Target       string   `json:"target"`
	Namespace    string   `json:"namespace"`
	At           string   `json:"at"`
	Window       string   `json:"window"`
	After        string   `json:"after"`
	WantTop      string   `json:"wantTop"`
	WantContains string   `json:"wantContains"`
	MinScore     *float64 `json:"minScore"`
	Forbid       []string `json:"forbid"`
	Objects      []*unstructured.Unstructured
}

// Load reads a scenario file. The first document is the header. The rest are objects.
func Load(path string) (*Scenario, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	docs := splitDocs(raw)
	if len(docs) == 0 {
		return nil, fmt.Errorf("%s is empty", path)
	}
	var sc Scenario
	if err := yaml.Unmarshal(docs[0], &sc); err != nil {
		return nil, fmt.Errorf("%s header: %w", path, err)
	}
	if sc.Name == "" || sc.Target == "" {
		return nil, fmt.Errorf("%s needs a name and a target", path)
	}
	for i, doc := range docs[1:] {
		var m map[string]any
		if err := yaml.Unmarshal(doc, &m); err != nil {
			return nil, fmt.Errorf("%s doc %d: %w", path, i+2, err)
		}
		if len(m) == 0 {
			continue
		}
		u := &unstructured.Unstructured{Object: m}
		if api, ok := m["apiVersion"].(string); ok {
			u.SetAPIVersion(api)
		}
		if kind, ok := m["kind"].(string); ok {
			u.SetKind(kind)
		}
		if u.GetKind() == "" {
			return nil, fmt.Errorf("%s doc %d has no kind", path, i+2)
		}
		sc.Objects = append(sc.Objects, u)
	}
	return &sc, nil
}

// Clients builds fake clients. Known kinds go to the typed client.
// Every object also gets a metadata entry with no spec and no data.
func (s *Scenario) Clients() (*kube.Clients, error) {
	scheme := kube.Scheme()
	var typed []runtime.Object
	var dyn []runtime.Object
	var meta []runtime.Object
	for _, u := range s.Objects {
		gvk := u.GroupVersionKind()
		obj, err := scheme.New(gvk)
		if err != nil {
			dyn = append(dyn, u.DeepCopy())
		} else {
			if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, obj); err != nil {
				return nil, fmt.Errorf("%s %s: %w", gvk.Kind, u.GetName(), err)
			}
			typed = append(typed, obj)
		}
		partial := &metav1.PartialObjectMetadata{}
		partial.SetGroupVersionKind(gvk)
		partial.SetName(u.GetName())
		partial.SetNamespace(u.GetNamespace())
		partial.SetLabels(u.GetLabels())
		partial.SetAnnotations(u.GetAnnotations())
		partial.SetManagedFields(u.GetManagedFields())
		partial.SetCreationTimestamp(u.GetCreationTimestamp())
		meta = append(meta, partial)
	}
	ns := s.Namespace
	if ns == "" {
		ns = "default"
	}
	return kube.NewFake(ns, kube.Bundle{Typed: typed, Dynamic: dyn, Metadata: meta}), nil
}

func splitDocs(raw []byte) [][]byte {
	lines := bytes.Split(raw, []byte("\n"))
	var docs [][]byte
	var cur []byte
	flush := func() {
		if len(bytes.TrimSpace(cur)) > 0 {
			docs = append(docs, append([]byte(nil), cur...))
		}
		cur = nil
	}
	for _, line := range lines {
		if bytes.Equal(bytes.TrimSpace(line), []byte("---")) {
			flush()
			continue
		}
		cur = append(cur, line...)
		cur = append(cur, '\n')
	}
	flush()
	return docs
}
