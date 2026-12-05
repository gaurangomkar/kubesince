// Package model holds the timeline types shared by sources, ranking and renderers.
package model

import (
	"fmt"
	"maps"
	"strings"
	"time"
)

// Confidence is how much the timestamp can be trusted.
type Confidence string

const (
	ConfidenceExact       Confidence = "exact"
	ConfidenceLastWriter  Confidence = "last-writer"
	ConfidenceApproximate Confidence = "approximate"
)

// Relation is how an object sits relative to the workload under investigation.
type Relation string

const (
	RelationTarget        Relation = "target"
	RelationDependency    Relation = "dependency"
	RelationSameNamespace Relation = "same-namespace"
	RelationCluster       Relation = "cluster"
)

// Kind is the sort of change a line describes. Weights live next to these names.
type Kind string

const (
	KindRollout      Kind = "rollout"
	KindImageChange  Kind = "image-change"
	KindConfigWrite  Kind = "config-write"
	KindScale        Kind = "scale"
	KindRestart      Kind = "restart"
	KindOOM          Kind = "oom"
	KindEviction     Kind = "eviction"
	KindHelmRelease  Kind = "helm-release"
	KindGitOpsSync   Kind = "gitops-sync"
	KindNodeChange   Kind = "node-change"
	KindDeploy       Kind = "deploy"
	KindMerge        Kind = "merge"
	KindWarningEvent Kind = "warning-event"
)

// Source names. Rank looks for SourceWorkload when it hunts for rollbacks.
const (
	SourceWorkload = "workload"
	SourceFieldMgr = "fieldmgr"
	SourceEvents   = "events"
	SourceScaling  = "scaling"
	SourceHelm     = "helm"
	SourceGitOps   = "gitops"
	SourceGitHub   = "github"
)

// Ref points at one object. Namespace is empty for cluster-scoped kinds.
type Ref struct {
	Kind      string `json:"kind"`
	Namespace string `json:"namespace,omitempty"`
	Name      string `json:"name"`
}

// String renders kind/namespace/name with a lower-case kind, matching the table header.
func (r Ref) String() string {
	kind := strings.ToLower(r.Kind)
	if r.Namespace == "" {
		if kind == "" {
			return r.Name
		}
		return kind + "/" + r.Name
	}
	return kind + "/" + r.Namespace + "/" + r.Name
}

// Key is a stable identity used for collapse and rollback grouping.
func (r Ref) Key() string {
	return r.Kind + "/" + r.Namespace + "/" + r.Name
}

// Factor is one extra multiplier on top of the four base weights.
type Factor struct {
	Name  string
	Value float64
}

// Factors is the score breakdown printed by --explain.
type Factors struct {
	Scope      float64
	Kind       float64
	Time       float64
	Confidence float64
	Extra      []Factor
}

// Product multiplies the four weights and any extra rules, then clamps to 0..1.
func (f Factors) Product() float64 {
	p := f.Scope * f.Kind * f.Time * f.Confidence
	for _, e := range f.Extra {
		p *= e.Value
	}
	if p < 0 {
		return 0
	}
	if p > 1 {
		return 1
	}
	return p
}

// Event is one line on the timeline.
type Event struct {
	Time       time.Time
	Source     string
	Kind       Kind
	Object     Ref
	Summary    string
	Headline   string
	Details    map[string]string
	Confidence Confidence
	Relation   Relation
	Score      float64
	Factors    Factors
	Rules      []string
}

// HeadlineText is the top-suspect line. It falls back to the timeline summary.
func (e Event) HeadlineText() string {
	if e.Headline != "" {
		return e.Headline
	}
	return e.Summary
}

// Explain renders the four factors and any rule that fired.
func (e Event) Explain() string {
	b := fmt.Sprintf("%.2f = scope %.2f x kind %.2f x time %.2f x confidence %.2f",
		e.Score, e.Factors.Scope, e.Factors.Kind, e.Factors.Time, e.Factors.Confidence)
	seen := map[string]bool{}
	for _, x := range e.Factors.Extra {
		b += fmt.Sprintf(" x %s %.2f", x.Name, x.Value)
		seen[x.Name] = true
	}
	var notes []string
	for _, r := range e.Rules {
		if !seen[r] {
			notes = append(notes, r)
		}
	}
	if len(notes) > 0 {
		b += " [" + strings.Join(notes, ", ") + "]"
	}
	return b
}

// Clone copies the event so ranking can annotate without touching the caller.
func (e Event) Clone() Event {
	out := e
	if e.Details != nil {
		out.Details = maps.Clone(e.Details)
	}
	if e.Rules != nil {
		out.Rules = append([]string(nil), e.Rules...)
	}
	if e.Factors.Extra != nil {
		out.Factors.Extra = append([]Factor(nil), e.Factors.Extra...)
	}
	return out
}

// Detail returns a details value or empty.
func (e Event) Detail(key string) string {
	if e.Details == nil {
		return ""
	}
	return e.Details[key]
}
