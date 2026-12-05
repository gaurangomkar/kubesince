# Sources

A source implements `Available` and `Collect`. `Available` says whether this cluster (or this config) can answer. `Collect` returns events in the window. Both are read-only. A missing optional API returns no events and a one-line warning, not an error.

| Source | Where the data comes from | What you get | How good the timestamp is |
|---|---|---|---|
| workload | ReplicaSets owned by a Deployment, or ControllerRevisions owned by a StatefulSet or DaemonSet | one event per revision whose `creationTimestamp` is inside the window, with a diff against the previous revision | exact, limited by `revisionHistoryLimit` |
| fieldmgr | `metadata.managedFields` via the metadata API | the manager, the time, and the field paths. ConfigMap and Secret lines name keys, not values | last writer only |
| events | core v1 Events and `events.k8s.io/v1` Events, plus pod `lastState` and an `Evicted` pod status | warnings, OOMKilled (exit code and restart count), other restarts, evictions, probe failures | exact while the Event exists; the last termination is the only container state kept |
| scaling | HPA `status.lastScaleTime`, `SuccessfulRescale` events, Node `creationTimestamp` and taint `timeAdded` | `scaled 6 -> 3` when the event records the old size, otherwise `scaled to N`; node joined, cordoned, or tainted | exact for those timestamps. A cordon without `timeAdded` is not shown |
| helm | Secrets of type `helm.sh/release.v1` whose label `name` or `meta.helm.sh/release-name` matches the workload | revision, chart name and version, app version, status, `info.last_deployed` | exact. The workload needs `meta.helm.sh/release-name` or `app.kubernetes.io/instance` |
| gitops | Argo CD Applications in the workload namespace and in `argocd`; Flux Kustomizations and HelmReleases in the workload namespace | one line per history entry in the window. Flux with no history uses the Ready condition | Argo history is exact. A Flux condition is approximate: it is only the last transition |
| github | `GET /repos/{owner}/{repo}/deployments`, `/pulls`, `/actions/runs` | deployments (preferring a success status time), merged PRs, successful and failed workflow runs | exact. Off until `--github-repo` or `githubRepo` is set. `GITHUB_TOKEN` or `GH_TOKEN` is sent as a bearer token when set |

## Relations

| Relation | Used for |
|---|---|
| target | the workload, its pods, its ReplicaSets, and a Helm release that carries the workload's release label |
| dependency | a referenced ConfigMap, Secret, PVC, Service, Ingress, HPA, or a node the pods ran on; an Argo CD app or Flux object aimed at this namespace; a GitHub deploy whose SHA matches the running image tag |
| same-namespace | an object in the namespace that the subject does not reference |
| cluster | everything else, including a GitHub event that does not match the image |

## What the diff will say

Workload diffs compare pod templates after stripping `pod-template-hash` and `kubectl.kubernetes.io/restartedAt`.

- Image: `image app 1.8.2 -> 1.9.0` when only the tag changed.
- Env: `env FOO changed`. The value is not printed unless `--show-values` is set, and even then it is truncated. A `secretKeyRef` is never printed as a value.
- ConfigMap and Secret refs: the name was added, removed, or swapped. Not the contents.
- Command and args: `command app changed`, unless `--show-values`.
- Probes: `liveness probe app changed`. The probe body is not printed.
- Resources: `resources app request cpu 100m -> 500m` when it fits on the line.

Field manager lines look like `written by argocd-controller (key PAYMENTS_URL)`. `--show-values` appends a truncated ConfigMap value. It never fetches Secret data. Helm decoding unmarshals into a struct that has no `values`, `manifest`, or `config` field. A test locks that in.

## Optional means optional

Helm with no matching release label returns nothing. GitOps with no CRDs is "Argo CD and Flux CRDs are not installed". GitHub with no repo is "github repo not configured". A 404 or a rate limit from GitHub is a warning and zero events. None of these change the exit code.
