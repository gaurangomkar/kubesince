# Ranking

```
score = scope × kind × time × confidence
```

The result is clamped to 0..1 and rounded to 4 decimal places. The table prints 2.

## Defaults

These are the values in `.kubesince.yaml` when you do not set them. The code lives in `internal/model/weights.go`.

| Factor | Value |
|---|---|
| scope target | 1.0 |
| scope dependency | 0.8 |
| scope same-namespace | 0.35 |
| scope cluster | 0.3 |
| kind image-change | 1.0 |
| kind helm-release | 0.9 |
| kind gitops-sync | 0.85 |
| kind config-write | 0.8 |
| kind rollout | 0.8 |
| kind deploy, merge | 0.6 |
| kind node-change | 0.45 |
| kind scale | 0.35 |
| kind oom, restart, eviction | 0.25 |
| kind warning-event | 0.2 |
| confidence exact | 1.0 |
| confidence last-writer | 0.8 |
| confidence approximate | 0.6 |

Time, for an event before `--at`:

```
time = 0.5 ^ (age / halfLife)
```

`halfLife` defaults to 20m. An event exactly 20 minutes earlier has time weight 0.5.

If the event is inside `--grace` (default 30s) before the incident, multiply by `graceMultiplier` (default 0.5). The symptom was already in progress. The line is tagged `grace`.

An event after `--at` does not decay. Its time weight is `afterWeight` (default 0.15) and the line is tagged `after`.

An event at exactly `--at` has time weight 1.

## Rules

Each rule is covered by a table test in `internal/rank`.

**Restart.** If the only template differences are `pod-template-hash` and `kubectl.kubernetes.io/restartedAt`, the kind weight becomes `restartWeight` (default 0.5) instead of 0.8. The summary says `restarted (rollout restart)`.

**Rollback.** Walk the revisions of one workload. If revision N's cleaned template hash equals revision N-2, and N-1 was different, N is a rollback. Multiply its score by `rollbackMultiplier` (default 0.3). The line is tagged `rollback`.

**Undone.** If the incident time is before that rollback, the revision it undid (N-1) is multiplied by `undoneMultiplier` (default 0.5). The idea is that the bad change was still the live one when the incident started, and the rollback came later as a fix. If the rollback already happened before the incident, N-1 is left alone and the time decay does the work.

**Collapse.** Events from the same source and the same object within `collapse` (default 60s) become one line. The line keeps the highest score, the earliest time, and the summaries joined with `; `. It is tagged `collapsed` in `--explain` only.

**Order.** Score descending, then time descending, then object name ascending. Ties do not shuffle between runs.

**Cutoff.** Lines under `--min-score` (default 0.1) are hidden. A quiet window prints `No changes found in this window.` and exits 0.

## Explain

```
0.25 = scope 1.00 x kind 1.00 x time 0.84 x confidence 1.00 x rollback 0.30 [after]
```

The product of the printed factors is the score, before the two-decimal rounding of the line itself.
