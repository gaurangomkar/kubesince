package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/gaurangomkar/kubesince/internal/config"
	"github.com/gaurangomkar/kubesince/internal/kube"
	"github.com/gaurangomkar/kubesince/internal/model"
	"github.com/gaurangomkar/kubesince/internal/rank"
	"github.com/gaurangomkar/kubesince/internal/render"
	"github.com/gaurangomkar/kubesince/internal/source"
	"github.com/gaurangomkar/kubesince/internal/source/builtin"
	"github.com/gaurangomkar/kubesince/internal/subject"
)

// Request is one timeline run against clients the caller already built.
type Request struct {
	Target     string
	Namespace  string
	At         time.Time
	Config     config.Config
	Clients    *kube.Clients
	Format     string
	Explain    bool
	ShowValues bool
	NoColor    bool
	Sources    []string
	GithubRepo string
}

// Result is the rendered report plus non-fatal notes.
type Result struct {
	Output   string
	Warnings []string
}

// RunWithClients resolves the target, collects every selected source, ranks and renders.
func RunWithClients(ctx context.Context, req Request) (Result, error) {
	target, err := subject.ParseTarget(req.Target)
	if err != nil {
		return Result{}, exitErr(1, err)
	}
	ns := req.Namespace
	if ns == "" {
		ns = req.Config.Namespace
	}
	if req.Clients != nil && ns == "" {
		ns = req.Clients.Namespace
	}
	subj, err := subject.Resolve(ctx, req.Clients, ns, target)
	if err != nil {
		return Result{}, exitErr(2, err)
	}
	selected, err := source.Select(builtin.Sources(), req.Sources)
	if err != nil {
		return Result{}, exitErr(1, err)
	}
	env := &source.Env{
		Clients:     req.Clients,
		ShowValues:  req.ShowValues,
		GithubRepo:  req.GithubRepo,
		GithubToken: githubToken(),
	}
	window := model.NewWindow(req.At, req.Config.Window, req.Config.After)
	var events []model.Event
	var notes []string
	for _, src := range selected {
		ok, why := src.Available(ctx, env)
		if !ok {
			notes = append(notes, src.Name()+": "+why)
			continue
		}
		ev, err := src.Collect(ctx, env, subj, window)
		if err != nil {
			notes = append(notes, src.Name()+": "+err.Error())
			continue
		}
		events = append(events, ev...)
	}
	notes = append(notes, env.Warnings()...)
	ranked := rank.Apply(events, rankOptions(req.Config, req.At))
	ranked = filterScore(ranked, req.Config.MinScore)
	format := req.Format
	if format == "" {
		format = req.Config.Output
	}
	top := req.Config.Top
	if top == 0 {
		top = model.DefaultTop
	}
	var buf bytes.Buffer
	err = render.Write(&buf, format, render.Report{
		Target:  subj.Target,
		At:      req.At,
		Window:  window,
		Events:  ranked,
		Top:     top,
		Explain: req.Explain,
		Color:   !req.NoColor,
	})
	if err != nil {
		return Result{}, exitErr(1, err)
	}
	return Result{Output: buf.String(), Warnings: notes}, nil
}

func rankOptions(cfg config.Config, at time.Time) rank.Options {
	return rank.Options{
		At:                 at,
		HalfLife:           cfg.HalfLife,
		Grace:              cfg.Grace,
		AfterWeight:        cfg.AfterWeight,
		GraceMultiplier:    cfg.GraceMultiplier,
		RollbackMultiplier: cfg.RollbackMultiplier,
		UndoneMultiplier:   cfg.UndoneMultiplier,
		RestartWeight:      cfg.RestartWeight,
		Collapse:           cfg.Collapse,
		Scope:              scopeMap(cfg),
		Kind:               kindMap(cfg),
		Confidence:         confMap(cfg),
	}
}

func scopeMap(cfg config.Config) map[model.Relation]float64 {
	out := map[model.Relation]float64{}
	for k, v := range cfg.Weights.Scope {
		out[model.Relation(k)] = v
	}
	return out
}

func kindMap(cfg config.Config) map[model.Kind]float64 {
	out := map[model.Kind]float64{}
	for k, v := range cfg.Weights.Kind {
		out[model.Kind(k)] = v
	}
	return out
}

func confMap(cfg config.Config) map[model.Confidence]float64 {
	out := map[model.Confidence]float64{}
	for k, v := range cfg.Weights.Confidence {
		out[model.Confidence(k)] = v
	}
	return out
}

func filterScore(events []model.Event, min float64) []model.Event {
	if min <= 0 {
		return events
	}
	out := make([]model.Event, 0, len(events))
	for _, e := range events {
		if e.Score+1e-9 >= min {
			out = append(out, e)
		}
	}
	return out
}

func githubToken() string {
	if v := os.Getenv("GITHUB_TOKEN"); v != "" {
		return v
	}
	return os.Getenv("GH_TOKEN")
}

func printWarnings(w io.Writer, notes []string) {
	for _, n := range notes {
		_, _ = fmt.Fprintln(w, n)
	}
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}
