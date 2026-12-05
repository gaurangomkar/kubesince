// Package builtin lists the sources the CLI runs.
package builtin

import (
	"github.com/gaurangomkar/kubesince/internal/source"
	"github.com/gaurangomkar/kubesince/internal/source/events"
	"github.com/gaurangomkar/kubesince/internal/source/fieldmgr"
	"github.com/gaurangomkar/kubesince/internal/source/github"
	"github.com/gaurangomkar/kubesince/internal/source/gitops"
	"github.com/gaurangomkar/kubesince/internal/source/helm"
	"github.com/gaurangomkar/kubesince/internal/source/scaling"
	"github.com/gaurangomkar/kubesince/internal/source/workload"
)

// Sources returns every built-in source in a stable order.
func Sources() []source.Source {
	return []source.Source{
		workload.New(),
		fieldmgr.New(),
		events.New(),
		scaling.New(),
		helm.New(),
		gitops.New(),
		github.New(),
	}
}
