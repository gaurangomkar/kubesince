// Package subject turns a target like deploy/checkout into the workload,
// its pods, and the objects the pod spec points at.
package subject

import (
	"fmt"
	"strings"
)

// Target is a parsed CLI argument.
// Kind is empty when the user passed a bare name.
type Target struct {
	Kind string
	Name string
}

// ParseTarget accepts deploy/checkout, sts/db, ds/agent, or a bare name.
func ParseTarget(raw string) (Target, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Target{}, fmt.Errorf("target is empty")
	}
	kind, name, ok := strings.Cut(raw, "/")
	if !ok {
		if strings.Contains(raw, " ") {
			return Target{}, fmt.Errorf("target %q should look like deploy/checkout", raw)
		}
		return Target{Name: raw}, nil
	}
	if name == "" || strings.Contains(name, "/") {
		return Target{}, fmt.Errorf("target %q should look like deploy/checkout", raw)
	}
	switch strings.ToLower(kind) {
	case "deploy", "deployment":
		return Target{Kind: "Deployment", Name: name}, nil
	case "sts", "statefulset":
		return Target{Kind: "StatefulSet", Name: name}, nil
	case "ds", "daemonset":
		return Target{Kind: "DaemonSet", Name: name}, nil
	default:
		return Target{}, fmt.Errorf("unknown kind %q in target %q", kind, raw)
	}
}
