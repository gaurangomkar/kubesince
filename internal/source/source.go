// Package source defines the read-only collectors that build a timeline.
package source

import (
	"context"
	"net/http"
	"sync"

	"github.com/gaurangomkar/kubesince/internal/kube"
	"github.com/gaurangomkar/kubesince/internal/model"
	"github.com/gaurangomkar/kubesince/internal/subject"
)

// Env is the shared context for a run: clients, flags, and non-fatal warnings.
type Env struct {
	Clients     *kube.Clients
	ShowValues  bool
	GithubRepo  string
	GithubToken string
	GithubBase  string
	HTTP        *http.Client

	mu       sync.Mutex
	warnings []string
}

// Warn records a one-line note. A warning never fails the run.
func (e *Env) Warn(msg string) {
	if e == nil || msg == "" {
		return
	}
	e.mu.Lock()
	e.warnings = append(e.warnings, msg)
	e.mu.Unlock()
}

// Warnings returns the notes collected so far.
func (e *Env) Warnings() []string {
	if e == nil {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.warnings...)
}

// Namespace is the default namespace from the kubeconfig, or "default".
func (e *Env) Namespace() string {
	if e != nil && e.Clients != nil && e.Clients.Namespace != "" {
		return e.Clients.Namespace
	}
	return "default"
}

// Source collects events for one kind of signal.
type Source interface {
	Name() string
	// Available says whether this source can run here, and if not, why in one short line.
	Available(ctx context.Context, env *Env) (bool, string)
	// Collect returns events for the subject inside the window. It must be read-only,
	// must respect ctx, and must not return an error for a missing optional resource.
	Collect(ctx context.Context, env *Env, subj *subject.Subject, w model.Window) ([]model.Event, error)
}
