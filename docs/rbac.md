# RBAC

`kubesince rbac` prints `deploy/rbac.yaml`. The same bytes are in `examples/rbac.yaml`.

Every rule is `get` and `list`. There is no `watch`, `create`, `update`, `patch`, or `delete`. The client refuses those verbs even if a binding accidentally grants them.

## ClusterRole `kubesince-read`

| API group | Resources | Why |
|---|---|---|
| `""` | pods | the workload's pods, including `lastState` and `nodeName` |
| `""` | events | warnings, probe failures, eviction and scale messages |
| `""` | configmaps | last-writer metadata, and values only when `--show-values` is set |
| `""` | secrets | Helm release secrets. Other secrets are read through the metadata API, which does not return `data` |
| `""` | services | Services whose selector matches the pod labels |
| `""` | persistentvolumeclaims | PVCs mounted by the pod template |
| `""` | nodes | creation time and taints for nodes that ran the pods. Nodes are cluster-scoped, so a Role cannot grant this |
| `apps` | deployments, replicasets, statefulsets, daemonsets, controllerrevisions | the target and its revision history |
| `autoscaling` | horizontalpodautoscalers | scale target and `lastScaleTime` |
| `networking.k8s.io` | ingresses | Ingresses that route to the workload's Services |
| `events.k8s.io` | events | the newer Events API, used when the core Event list is empty |
| `argoproj.io` | applications | Argo CD sync history |
| `kustomize.toolkit.fluxcd.io` | kustomizations | Flux sync status |
| `helm.toolkit.fluxcd.io` | helmreleases | Flux Helm release history |

## Role

The Role in the same file drops `nodes`. Bind it in one namespace when that is all you can grant. Node lines will be missing and the scaling source will say so if the Node list is forbidden and the HPA list is also forbidden. If HPAs are visible, scaling still runs and skips nodes.

Argo CD Applications that live in the `argocd` namespace need a binding there too, or a ClusterRole. The gitops source lists the workload namespace and `argocd`.
