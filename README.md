# kubesince

Rebuild the timeline of what changed around a Kubernetes workload before an incident, from the cluster itself, with nothing to install.

You point it at a workload and a time. It prints a ranked timeline of what the cluster still remembers: ReplicaSet revisions and the template diff, ConfigMap and Secret writes (metadata only), Helm releases, Argo CD and Flux syncs, HPA scaling, node changes, pod restarts and OOM kills, warning events, and, if you ask, GitHub deployments and merged pull requests. Each line says how sure the timestamp is. It is read-only. It installs nothing. It never reads Secret values.

## Sample

This is the output of the `bad-image-rollout` fixture in `testdata/scenarios`. The test checks that this block stays in sync with that run.

<!-- sample:begin -->

```
Target: deployment/shop/checkout    Incident: 2026-12-05 02:14:00 UTC    Window: 2h

Top suspects
 1. 02:12:41  image app 1.8.2 -> 1.9.0 (ReplicaSet checkout-7c9d, revision 14)   score 0.96  exact
 2. 02:09:10  ConfigMap checkout-env written by argocd-controller (key PAYMENTS_URL)   score 0.43  last-writer
 3. 02:13:20  OOMKilled, exit 137, restarts 3 (pod checkout-7c9d-x2)   score 0.24  exact

Timeline
 01:58:33  hpa        checkout          scaled 6 -> 3
 02:09:10  configmap  checkout-env      written by argocd-controller (key PAYMENTS_URL)  [last-writer]
 02:12:41  rollout    checkout          image app 1.8.2 -> 1.9.0, revision 14
 02:13:20  pod        checkout-7c9d-x2  OOMKilled, exit 137, restarts 3
```

<!-- sample:end -->

The HPA scale is on the timeline and not in the top three. It is older, and a very recent OOM still outranks it. `--explain` prints the four factors.

## Why

Most outages follow a change. The [Google SRE book](https://sre.google/sre-book/introduction/) says it in chapter 1: most outages are caused by some kind of change. During an incident the question is "what changed?", and people still answer it by hand with `kubectl rollout history`, Helm, Argo CD, GitHub and Slack.

A few writeups of the same gap:

- [r/sre, "Agentic help to reduce alert fatigue"](https://www.reddit.com/r/sre/comments/1udhck8/agentic_help_to_reduce_alert_fatigue/) (23 Jun 2026). Two SREs lose time to a typo'd env var in a staging ConfigMap. The useful part is the boring correlation: what changed, and what depends on what.
- [r/devops, "Thinking about building an AI on-call investigation tool"](https://www.reddit.com/r/devops/comments/1twv0fn/thinking_about_building_an_ai_oncall/) (4 Jun 2026). The slow part is correlating the alert with recent changes. People do not trust a summary they cannot verify.
- [dev.to, "Building a flight recorder for Kubernetes incidents"](https://dev.to/yohansenadheera/building-a-flight-recorder-for-kubernetes-incidents-30e1) (1 Dec 2026). The crashed pod and the change before it are often gone by the time you look. Ranking by scope, time and kind is the whole trick, and reverts are easy to get wrong.
- [Show HN: Valiant](https://news.ycombinator.com/item?id=46902702). Something changed and nobody could tell what actually caused the production issue.
- [Show HN: Kroot](https://news.ycombinator.com/item?id=47304755). Dependency-graph root cause analysis for Kubernetes.
- [X, @natishalom](https://x.com/natishalom/status/2125239689158500733) (24 Nov 2026). An AI SRE failed the same incident 13 times. A map of the system and a record of what changed fixed it.
- [Who changed this object?](https://kubi.live/blog/kubernetes-audit-log-who-deleted-changed-object). `managedFields` only keeps the last writer. Audit logs have to be turned on beforehand.
- [KubeCon NA 2026](https://endusers.cncf.io/events/2026/kubecon-na/) talks on MCP-backed triage said the same thing from the other side: agents need typed, verifiable context, not a pile of raw text.

Other tools exist. `kubectl-blame` style tools and `kubectl-snapshot` exist. KubeGlass is a product. PageRewind and OpsAutopsy record continuously, which means they had to be installed before the incident. kubesince is the option for "I have no recorder and the incident already happened." It cannot see what the cluster has already forgotten. That list is in [docs/limitations.md](docs/limitations.md).

## Install

From source, with Go 1.22 or newer:

```
go install github.com/gaurangomkar/kubesince/cmd/kubesince@latest
```

Release archives for linux, darwin and windows (amd64 and arm64) are attached to each GitHub release. Each archive contains `kubesince` and `kubectl-since`, so `kubectl since deploy/checkout` works once the directory is on `PATH`.

A container image is published to `ghcr.io/gaurangomkar/kubesince` from `gcr.io/distroless/static-debian12:nonroot`.

The kubectl plugin is not in krew-index yet. `.krew.yaml` is the manifest to send. Someone still has to open that pull request by hand. See [docs/install.md](docs/install.md).

## Quickstart

```
kubesince deploy/checkout -n shop --at 40m
kubesince deploy/checkout -n shop --at 2026-12-05T02:14:00Z --explain -o markdown
kubesince sources
```

`--at` accepts an RFC3339 timestamp, a clock time like `14:05` (today, in your local zone), or a duration ago such as `40m`. The default is now. The look-back window is 2h. Events up to 15m after the incident stay on the timeline and are labelled `after`, because those are usually people trying fixes.

`kubesince rbac` prints a read-only ClusterRole and Role. It does not need a cluster. `kubesince sources` lists each source and, when one cannot run, one line saying why.

## What it can see

| Source | Where the data comes from | What you get | How good the timestamp is |
|---|---|---|---|
| workload | ReplicaSets and ControllerRevisions owned by the target, ordered by revision | one event per revision, with a template diff (image, command, args, resources, probes, env names, referenced ConfigMaps and Secrets) | exact (`creationTimestamp`), but only as many revisions as `revisionHistoryLimit` kept |
| fieldmgr | `metadata.managedFields` on the target and on every ConfigMap, Secret, PVC, Service, HPA and Ingress it references | who last wrote which field set, and when | last writer only: earlier writes by the same manager are gone |
| events | core Events, pod `status.containerStatuses[].lastState`, pod conditions | warnings, OOMKilled with exit code, restarts, evictions, probe failures | exact while Events live (about an hour by default); container state is exact for the last termination only |
| scaling | HPA status and conditions, Node objects for nodes that ran the pods | scale moves, node joined, cordoned or tainted | HPA: `lastScaleTime` or the scale event; node: creation time and taint `timeAdded` |
| helm | `sh.helm.release.v1.*` Secrets for the release named by `meta.helm.sh/release-name` or `app.kubernetes.io/instance` | revision, chart, app version, status, deployed time | exact |
| gitops | Argo CD `Application.status.history` and `operationState`; Flux `Kustomization` and `HelmRelease` status | sync time, revision, who triggered it when that was recorded | exact for Argo history; last transition for Flux |
| github | GitHub REST: deployments, merged PRs, workflow runs | deploy and merge markers, linked to the image tag when the tag is a commit SHA | exact, and off unless you set a repo |

Details and the ranking numbers are in [docs/sources.md](docs/sources.md) and [docs/ranking.md](docs/ranking.md).

## RBAC

`get` and `list` only. `kubesince rbac` prints the manifest, which is also `deploy/rbac.yaml`. A namespaced Role cannot see Nodes, so node changes need the ClusterRole. The reason for each rule is in [docs/rbac.md](docs/rbac.md).

## Ranking, in five lines

`score = scope × kind × time × confidence`, clamped to 0..1.

Scope is 1.0 for the workload, 0.8 for something it references, 0.35 for anything else in the namespace, 0.3 for cluster-level noise. An image change outranks a scale. Events before the incident decay with a 20 minute half-life, and anything inside the 30s grace window is halved because the symptom was already happening. Events after the incident stay at 0.15. A rollback is multiplied by 0.3. `kubectl rollout restart` is a restart, not a spec change.

`--explain` prints the four factors and any rule that fired. The numbers, and how to change them, are in [docs/ranking.md](docs/ranking.md).

## What it cannot do

It does not know the root cause. It ranks suspects from what is still in the API.

`managedFields` keeps one entry per manager. ReplicaSet history stops at `revisionHistoryLimit`. Events expire. Manager names are chosen by the client and can be wrong. Clocks differ between the API server, GitHub and your laptop. Nothing outside the cluster shows up unless you set `--github-repo`. Full list: [docs/limitations.md](docs/limitations.md).

## Other tools

| Tool | Needs something installed first? | Works after the incident with only a kubeconfig? |
|---|---|---|
| kubesince | no | yes, for whatever the cluster still has |
| kubectl-snapshot | a snapshot taken beforehand | no |
| PageRewind, OpsAutopsy | a recorder running before the incident | no |
| KubeGlass | a commercial agent | no |
| API audit logs | audit logging enabled before the change | only if the logs were already on |
| `kubectl rollout history` | nothing | revisions only, no ranking, no ConfigMap or node context |

## Roadmap

The first issues to pick up are listed in [docs/starter-issues.md](docs/starter-issues.md) until they are filed on GitHub. A `--since-last-deploy` flag, `kubernetes.io/change-cause`, Karpenter NodeClaims, and a Homebrew tap are the ones at the top.

## Contributing

[CONTRIBUTING.md](CONTRIBUTING.md). Build with `make build`, test with `make test`.

## Licence

[MIT](LICENSE). Copyright (c) 2026 Gaurang Vishwasrao.
