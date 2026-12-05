# Writing a source

A source is a type with three methods. The registry is `internal/source/builtin`. Add the constructor there and the new name becomes a legal `--sources` value.

```go
type Source interface {
    Name() string
    // Available says whether this source can run here, and if not, why in one short line.
    Available(ctx context.Context, env *Env) (bool, string)
    // Collect returns events for the subject inside the window. It must be read-only,
    // must respect ctx, and must not return an error for a missing optional resource.
    Collect(ctx context.Context, env *Env, subj *subject.Subject, w model.Window) ([]model.Event, error)
}
```

`Available` should do one cheap list, or no call at all when the source is config-gated the way GitHub is. `Collect` returns `nil, nil` when the CRD is missing or the list is forbidden. Call `env.Warn` with a single sentence. Return a real error only when the request is worth failing the whole run over, which is rare. Context cancellation should be returned as-is.

Put the package under `internal/source/<name>`. Do not import the upstream project's Go module if a dynamic client and a few JSON fields will do. Argo CD and Flux are the pattern.

## Worked example

A source that reports a PodDisruptionBudget's last condition change. The timestamp is the condition's `lastTransitionTime`, so the confidence is approximate: we only see the latest transition.

```go
package pdb

import (
    "context"

    metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"github.com/gaurangomkar/kubesince/internal/kube"
    "github.com/gaurangomkar/kubesince/internal/model"
    "github.com/gaurangomkar/kubesince/internal/source"
    "github.com/gaurangomkar/kubesince/internal/subject"
)

type Source struct{}

func New() *Source { return &Source{} }

func (s *Source) Name() string { return "pdb" }

func (s *Source) Available(ctx context.Context, env *source.Env) (bool, string) {
    if env == nil || env.Clients == nil || env.Clients.Typed == nil {
        return false, "no cluster client"
    }
    _, err := env.Clients.Typed.PolicyV1().PodDisruptionBudgets(env.Namespace()).List(ctx, metav1.ListOptions{Limit: 1})
    if err != nil {
        return false, "cannot list poddisruptionbudgets: " + kube.Short(err)
    }
    return true, ""
}

func (s *Source) Collect(ctx context.Context, env *source.Env, subj *subject.Subject, w model.Window) ([]model.Event, error) {
    if err := ctx.Err(); err != nil {
        return nil, err
    }
    list, err := env.Clients.Typed.PolicyV1().PodDisruptionBudgets(subj.Target.Namespace).List(ctx, metav1.ListOptions{})
    if err != nil {
        if source.Soft(err) {
            env.Warn("pdb: " + kube.Short(err))
            return nil, nil
        }
        return nil, err
    }
    var out []model.Event
    for i := range list.Items {
        pdb := &list.Items[i]
        // Keep a budget whose selector matches the pod template. Skip the rest.
        for _, cond := range pdb.Status.Conditions {
            if !w.Contains(cond.LastTransitionTime.Time) {
                continue
            }
            out = append(out, model.Event{
                Time:       cond.LastTransitionTime.Time,
                Source:     s.Name(),
                Kind:       model.KindWarningEvent,
                Object:     model.Ref{Kind: "PodDisruptionBudget", Namespace: pdb.Namespace, Name: pdb.Name},
                Summary:    "pdb " + pdb.Name + " " + string(cond.Type) + " " + string(cond.Status),
                Confidence: model.ConfidenceApproximate,
                Relation:   model.RelationDependency,
            })
        }
    }
    return out, nil
}
```

Then in `internal/source/builtin/builtin.go`:

```go
pdb.New(),
```

Write a table test with `kube.NewFake`. Cover the missing-API path (`source.Soft`) and assert that a sentinel stuffed into an unrelated field does not show up in the summary. Add a row to the table in `docs/sources.md` and a line to `CHANGELOG.md`.

Policy v1 is a built-in API, so the typed client is enough. A CRD source should use `env.Clients.Dynamic` instead, the way `internal/source/gitops` does, and skip the import of that project's module.

Pick a `model.Kind` that already has a weight, or add one in `internal/model/weights.go` and document the number. Do not invent a confidence value. The set is `exact`, `last-writer`, and `approximate`.
