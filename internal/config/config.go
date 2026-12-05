// Package config loads .kubesince.yaml and fills in defaults.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/gaurangomkar/kubesince/internal/model"
	"sigs.k8s.io/yaml"
)

// Weights overrides the built-in ranking weights. Zero-value maps mean "use defaults".
type Weights struct {
	Scope      map[string]float64 `json:"scope"`
	Kind       map[string]float64 `json:"kind"`
	Confidence map[string]float64 `json:"confidence"`
}

// Config is the resolved configuration. Flags overwrite fields after Load.
type Config struct {
	Namespace          string
	Context            string
	Window             time.Duration
	After              time.Duration
	Grace              time.Duration
	HalfLife           time.Duration
	Collapse           time.Duration
	MinScore           float64
	Top                int
	Sources            []string
	ShowValues         bool
	NoColor            bool
	Output             string
	GithubRepo         string
	Weights            Weights
	RollbackMultiplier float64
	UndoneMultiplier   float64
	RestartWeight      float64
	AfterWeight        float64
	GraceMultiplier    float64
}

type fileConfig struct {
	Namespace          string       `json:"namespace"`
	Context            string       `json:"context"`
	Window             string       `json:"window"`
	After              string       `json:"after"`
	Grace              string       `json:"grace"`
	HalfLife           string       `json:"halfLife"`
	Collapse           string       `json:"collapse"`
	MinScore           *float64     `json:"minScore"`
	Top                *int         `json:"top"`
	Sources            []string     `json:"sources"`
	ShowValues         *bool        `json:"showValues"`
	NoColor            *bool        `json:"noColor"`
	Output             string       `json:"output"`
	GithubRepo         string       `json:"githubRepo"`
	RollbackMultiplier *float64     `json:"rollbackMultiplier"`
	UndoneMultiplier   *float64     `json:"undoneMultiplier"`
	RestartWeight      *float64     `json:"restartWeight"`
	AfterWeight        *float64     `json:"afterWeight"`
	GraceMultiplier    *float64     `json:"graceMultiplier"`
	Weights            *fileWeights `json:"weights"`
}

type fileWeights struct {
	Scope      map[string]float64 `json:"scope"`
	Kind       map[string]float64 `json:"kind"`
	Confidence map[string]float64 `json:"confidence"`
}

// Defaults returns the built-in configuration.
func Defaults() Config {
	return Config{
		Window:             model.DefaultWindow,
		After:              model.DefaultAfter,
		Grace:              model.DefaultGrace,
		HalfLife:           model.DefaultHalfLife,
		Collapse:           model.DefaultCollapse,
		MinScore:           model.DefaultMinScore,
		Top:                model.DefaultTop,
		Output:             "table",
		RollbackMultiplier: model.DefaultRollbackMultiplier,
		UndoneMultiplier:   model.DefaultUndoneMultiplier,
		RestartWeight:      model.DefaultRestartWeight,
		AfterWeight:        model.DefaultAfterWeight,
		GraceMultiplier:    model.DefaultGraceMultiplier,
		Weights: Weights{
			Scope:      defaultScopeMap(),
			Kind:       defaultKindMap(),
			Confidence: defaultConfidenceMap(),
		},
	}
}

func defaultScopeMap() map[string]float64 {
	return map[string]float64{
		string(model.RelationTarget):        model.DefaultScope(model.RelationTarget),
		string(model.RelationDependency):    model.DefaultScope(model.RelationDependency),
		string(model.RelationSameNamespace): model.DefaultScope(model.RelationSameNamespace),
		string(model.RelationCluster):       model.DefaultScope(model.RelationCluster),
	}
}

func defaultKindMap() map[string]float64 {
	kinds := []model.Kind{
		model.KindImageChange, model.KindHelmRelease, model.KindGitOpsSync,
		model.KindConfigWrite, model.KindRollout, model.KindDeploy, model.KindMerge,
		model.KindNodeChange, model.KindScale, model.KindOOM, model.KindRestart,
		model.KindEviction, model.KindWarningEvent,
	}
	out := make(map[string]float64, len(kinds))
	for _, k := range kinds {
		out[string(k)] = model.DefaultKindWeight(k)
	}
	return out
}

func defaultConfidenceMap() map[string]float64 {
	return map[string]float64{
		string(model.ConfidenceExact):       model.DefaultConfidenceWeight(model.ConfidenceExact),
		string(model.ConfidenceLastWriter):  model.DefaultConfidenceWeight(model.ConfidenceLastWriter),
		string(model.ConfidenceApproximate): model.DefaultConfidenceWeight(model.ConfidenceApproximate),
	}
}

// Load reads path when it is set. Otherwise it tries ./.kubesince.yaml and
// then ~/.kubesince.yaml. A missing default file is not an error.
func Load(path string) (Config, error) {
	cfg := Defaults()
	if path != "" {
		if err := applyFile(path, &cfg); err != nil {
			return cfg, err
		}
		return cfg, cfg.Validate()
	}
	candidates := []string{".kubesince.yaml"}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates, filepath.Join(home, ".kubesince.yaml"))
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err != nil {
			continue
		}
		if err := applyFile(p, &cfg); err != nil {
			return cfg, err
		}
		return cfg, cfg.Validate()
	}
	return cfg, nil
}

func applyFile(path string, cfg *Config) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read config %s: %w", path, err)
	}
	var f fileConfig
	if err := yaml.Unmarshal(raw, &f); err != nil {
		return fmt.Errorf("parse config %s: %w", path, err)
	}
	if f.Namespace != "" {
		cfg.Namespace = f.Namespace
	}
	if f.Context != "" {
		cfg.Context = f.Context
	}
	if f.Output != "" {
		cfg.Output = f.Output
	}
	if f.GithubRepo != "" {
		cfg.GithubRepo = f.GithubRepo
	}
	if f.Sources != nil {
		cfg.Sources = f.Sources
	}
	if f.MinScore != nil {
		cfg.MinScore = *f.MinScore
	}
	if f.Top != nil {
		cfg.Top = *f.Top
	}
	if f.ShowValues != nil {
		cfg.ShowValues = *f.ShowValues
	}
	if f.NoColor != nil {
		cfg.NoColor = *f.NoColor
	}
	if f.RollbackMultiplier != nil {
		cfg.RollbackMultiplier = *f.RollbackMultiplier
	}
	if f.UndoneMultiplier != nil {
		cfg.UndoneMultiplier = *f.UndoneMultiplier
	}
	if f.RestartWeight != nil {
		cfg.RestartWeight = *f.RestartWeight
	}
	if f.AfterWeight != nil {
		cfg.AfterWeight = *f.AfterWeight
	}
	if f.GraceMultiplier != nil {
		cfg.GraceMultiplier = *f.GraceMultiplier
	}
	if err := setDuration(&cfg.Window, f.Window, "window"); err != nil {
		return err
	}
	if err := setDuration(&cfg.After, f.After, "after"); err != nil {
		return err
	}
	if err := setDuration(&cfg.Grace, f.Grace, "grace"); err != nil {
		return err
	}
	if err := setDuration(&cfg.HalfLife, f.HalfLife, "halfLife"); err != nil {
		return err
	}
	if err := setDuration(&cfg.Collapse, f.Collapse, "collapse"); err != nil {
		return err
	}
	if f.Weights != nil {
		mergeMap(cfg.Weights.Scope, f.Weights.Scope)
		mergeMap(cfg.Weights.Kind, f.Weights.Kind)
		mergeMap(cfg.Weights.Confidence, f.Weights.Confidence)
	}
	return nil
}

func setDuration(dst *time.Duration, raw, name string) error {
	if raw == "" {
		return nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		return fmt.Errorf("config %s: %w", name, err)
	}
	*dst = d
	return nil
}

func mergeMap(dst, src map[string]float64) {
	if src == nil {
		return
	}
	for k, v := range src {
		dst[k] = v
	}
}

// Validate checks values that would make the score meaningless.
func (c Config) Validate() error {
	if c.Window <= 0 {
		return fmt.Errorf("window must be positive")
	}
	if c.After < 0 {
		return fmt.Errorf("after must not be negative")
	}
	if c.HalfLife <= 0 {
		return fmt.Errorf("halfLife must be positive")
	}
	if c.Grace < 0 {
		return fmt.Errorf("grace must not be negative")
	}
	if c.MinScore < 0 || c.MinScore > 1 {
		return fmt.Errorf("minScore must be between 0 and 1")
	}
	if c.Top < 0 {
		return fmt.Errorf("top must not be negative")
	}
	switch c.Output {
	case "table", "timeline", "markdown", "json":
	default:
		return fmt.Errorf("output must be table, timeline, markdown or json")
	}
	return nil
}

// ScopeWeight returns the configured scope weight, or the default.
func (c Config) ScopeWeight(rel model.Relation) float64 {
	if c.Weights.Scope != nil {
		if v, ok := c.Weights.Scope[string(rel)]; ok {
			return v
		}
	}
	return model.DefaultScope(rel)
}

// KindWeight returns the configured kind weight, or the default.
func (c Config) KindWeight(k model.Kind) float64 {
	if c.Weights.Kind != nil {
		if v, ok := c.Weights.Kind[string(k)]; ok {
			return v
		}
	}
	return model.DefaultKindWeight(k)
}

// ConfidenceWeight returns the configured confidence weight, or the default.
func (c Config) ConfidenceWeight(conf model.Confidence) float64 {
	if c.Weights.Confidence != nil {
		if v, ok := c.Weights.Confidence[string(conf)]; ok {
			return v
		}
	}
	return model.DefaultConfidenceWeight(conf)
}
