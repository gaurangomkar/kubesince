package render

import (
	"strconv"
	"strings"
	"time"

	"github.com/gaurangomkar/kubesince/internal/model"
)

func clock(t, zone time.Time) string {
	return t.In(zone.Location()).Format("15:04:05")
}

func instant(t time.Time) string {
	return t.Format("2006-01-02 15:04:05 MST")
}

func scoreText(s float64) string {
	return strconv.FormatFloat(s, 'f', 2, 64)
}

func category(e model.Event) string {
	switch e.Kind {
	case model.KindImageChange, model.KindRollout:
		return "rollout"
	case model.KindConfigWrite:
		if e.Object.Kind == "" {
			return "config"
		}
		return strings.ToLower(e.Object.Kind)
	case model.KindScale:
		k := strings.ToLower(e.Object.Kind)
		if k == "" || strings.Contains(k, "horizontalpodautoscaler") || k == "hpa" {
			return "hpa"
		}
		return "scale"
	case model.KindOOM, model.KindRestart, model.KindEviction:
		return "pod"
	case model.KindHelmRelease:
		return "helm"
	case model.KindGitOpsSync:
		return "gitops"
	case model.KindNodeChange:
		return "node"
	case model.KindDeploy:
		return "deploy"
	case model.KindMerge:
		return "merge"
	case model.KindWarningEvent:
		return "event"
	default:
		if e.Kind == "" {
			return "change"
		}
		return string(e.Kind)
	}
}

func confidenceTag(e model.Event) string {
	var tags []string
	if e.Confidence != "" && e.Confidence != model.ConfidenceExact {
		tags = append(tags, string(e.Confidence))
	}
	for _, r := range e.Rules {
		switch r {
		case "rollback", "restart", "after", "grace", "undone":
			tags = append(tags, r)
		}
	}
	if len(tags) == 0 {
		return ""
	}
	return "  [" + strings.Join(tags, ", ") + "]"
}

func paint(text string, score float64, on bool) string {
	if !on {
		return text
	}
	switch {
	case score >= 0.7:
		return "\033[1;31m" + text + "\033[0m"
	case score >= 0.4:
		return "\033[33m" + text + "\033[0m"
	default:
		return text
	}
}
