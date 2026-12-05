package source

import (
	apierrors "k8s.io/apimachinery/pkg/api/errors"

	"github.com/gaurangomkar/kubesince/internal/kube"
)

// Soft reports errors that mean an optional API or permission is missing.
// Callers turn those into a warning and keep going.
func Soft(err error) bool {
	if err == nil {
		return false
	}
	if apierrors.IsNotFound(err) || apierrors.IsForbidden(err) || apierrors.IsUnauthorized(err) {
		return true
	}
	return kube.IsMissing(err)
}
