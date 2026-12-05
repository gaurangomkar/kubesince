package model

import "time"

// Ranking defaults. docs/ranking.md quotes these numbers.
const (
	DefaultHalfLife           = 20 * time.Minute
	DefaultGrace              = 30 * time.Second
	DefaultAfterWeight        = 0.15
	DefaultGraceMultiplier    = 0.5
	DefaultRollbackMultiplier = 0.3
	DefaultUndoneMultiplier   = 0.5
	DefaultRestartWeight      = 0.5
	DefaultCollapse           = 60 * time.Second
	DefaultWindow             = 2 * time.Hour
	DefaultAfter              = 15 * time.Minute
	DefaultMinScore           = 0.1
	DefaultTop                = 3
)

// DefaultScope is the scope weight for a relation.
func DefaultScope(rel Relation) float64 {
	switch rel {
	case RelationTarget:
		return 1
	case RelationDependency:
		return 0.8
	case RelationSameNamespace:
		return 0.35
	case RelationCluster:
		return 0.3
	default:
		return 0.3
	}
}

// DefaultKindWeight is the kind weight. Restart-only rollouts do not use the
// restart symptom weight; rank replaces that case with DefaultRestartWeight.
func DefaultKindWeight(k Kind) float64 {
	switch k {
	case KindImageChange:
		return 1
	case KindHelmRelease:
		return 0.9
	case KindGitOpsSync:
		return 0.85
	case KindConfigWrite, KindRollout:
		return 0.8
	case KindDeploy, KindMerge:
		return 0.6
	case KindNodeChange:
		return 0.45
	case KindScale:
		return 0.35
	case KindOOM, KindRestart, KindEviction:
		return 0.25
	case KindWarningEvent:
		return 0.2
	default:
		return 0.2
	}
}

// DefaultConfidenceWeight is the confidence weight.
func DefaultConfidenceWeight(c Confidence) float64 {
	switch c {
	case ConfidenceExact:
		return 1
	case ConfidenceLastWriter:
		return 0.8
	case ConfidenceApproximate:
		return 0.6
	default:
		return 0.6
	}
}
