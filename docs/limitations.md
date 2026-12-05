# Limitations

kubesince ranks suspects. It does not decide the root cause. A high score means "this change is close to the workload, close to the time, and the kind of change that tends to break things." It can still be a coincidence.

## The cluster forgets

`metadata.managedFields` keeps the last write per manager. An earlier edit by `argocd-controller` is gone once that manager writes again. The timestamp is when that manager last touched its field set, not when a particular key changed.

ReplicaSet and ControllerRevision history stops at `spec.revisionHistoryLimit` (10 by default). A rollback can only be detected when both the bad revision and the one before it are still around. If N-2 has been deleted, the revert looks like a normal rollout.

Events expire. The default on most clusters is about an hour. After that, OOM and probe lines come only from the pod's `lastState`, and that field stores the last termination, not the one before it.

## Names and clocks

The manager string is whatever the client sent. `kubectl`, `argocd-controller`, and a controller's default name are hints, not an audit identity. A bad client can write any manager name.

`--at`, the API server, node taint times, and GitHub are different clocks. A few seconds of skew will move a line across the grace boundary. The tool does not try to correct for that.

## Outside the cluster

GitHub is the only out-of-cluster source, and only when you set the repo. Deploys that went out through a system that does not write a Deployment, a ReplicaSet, a Helm Secret, or an Argo CD history entry are invisible. A change to a database, a DNS record, or a cloud load balancer is invisible.

## What a line cannot tell you

An HPA event from the upstream controller says `New size: N` and does not record the previous size. `scaled 6 -> 3` is shown when the event message contains `old size`, `previous size`, or `from X to Y`. Otherwise the line says `scaled to N`.

A node that was cordoned without a `timeAdded` on the taint has no timestamp, so it is skipped rather than guessed.

Flux often keeps only the latest Ready condition. That is one transition, tagged approximate, not a history.

The score is a product of weights you can change. It is not a probability.
