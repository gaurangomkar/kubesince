# How it works

`kubesince deploy/checkout -n shop --at 40m` does five things, in order.

1. Parse the target. `deploy/checkout` is a Deployment. A bare name tries Deployment, then StatefulSet, then DaemonSet. The namespace comes from `-n`, then `.kubesince.yaml`, then the kubeconfig context.
2. Build a read-only client. The transport refuses every verb except GET and HEAD, and it refuses `watch=true`. If the API server cannot be reached, the process exits 2.
3. Resolve the subject. That is the workload, its current pod template, the pods selected by it, and the objects the template points at: ConfigMaps, Secrets, PVCs, Services whose selector matches, Ingresses that send traffic to those Services, HPAs whose `scaleTargetRef` points here, and the nodes the pods are on.
4. Ask each source for events inside the window. A source that cannot run (missing CRD, missing permission, GitHub repo not set) prints one line to stderr and is skipped. It does not fail the command.
5. Score the events, drop anything under `--min-score`, and print the top suspects plus a timeline.

The window starts `--window` before `--at` (default 2h) and ends `--after` after it (default 15m).

Exit codes:

| Code | Meaning |
|---|---|
| 0 | The run finished. No changes is still a successful run. |
| 1 | Bad flags, bad time, unknown source, bad config file. |
| 2 | The cluster could not be reached, or the target does not exist. |

`kubesince sources` and `kubesince rbac` do not need a working cluster. `sources` lists every source as unavailable and says why. `rbac` prints YAML.
