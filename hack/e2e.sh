#!/usr/bin/env bash
# End to end: kind cluster, a small app, a bad image, kubesince should name it.
# Not run on pull requests. See .github/workflows/e2e.yml.
set -euo pipefail

cd "$(dirname "$0")/.."

if ! command -v kind >/dev/null 2>&1; then
  echo "kind is not installed" >&2
  exit 1
fi
if ! command -v kubectl >/dev/null 2>&1; then
  echo "kubectl is not installed" >&2
  exit 1
fi

CLUSTER="${KIND_CLUSTER:-kubesince-e2e}"
created=0
if ! kind get clusters 2>/dev/null | grep -qx "$CLUSTER"; then
  kind create cluster --name "$CLUSTER"
  created=1
fi

cleanup() {
  if [[ "$created" == 1 && -z "${KUBESINCE_E2E_KEEP:-}" ]]; then
    kind delete cluster --name "$CLUSTER" >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT

kubectl config use-context "kind-${CLUSTER}"
kubectl apply -f hack/e2e/app.yaml
kubectl -n shop rollout status deploy/checkout --timeout=180s

kubectl -n shop set image deploy/checkout app=nginx:this-tag-does-not-exist
found=0
for _ in $(seq 1 30); do
  if kubectl -n shop get rs -o jsonpath='{range .items[*]}{.spec.template.spec.containers[0].image}{"\n"}{end}' | grep -q 'this-tag-does-not-exist'; then
    found=1
    break
  fi
  sleep 2
done
if [[ "$found" != 1 ]]; then
  echo "new ReplicaSet did not show up" >&2
  exit 1
fi

CGO_ENABLED=0 go build -o bin/kubesince ./cmd/kubesince
out="$(./bin/kubesince deploy/checkout -n shop --window 1h --no-color)"
printf '%s\n' "$out"
printf '%s\n' "$out" | grep -q 'this-tag-does-not-exist'
