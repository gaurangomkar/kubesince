# What changed: deployment/shop/checkout

Incident start: 2026-12-05 02:14:00 UTC

Window: 2h before, 15m after

## Top suspects

1. **02:12:41** image app 1.8.2 -> 1.9.0 (ReplicaSet checkout-7c9d, revision 14) — score 0.96, exact
2. **02:09:10** ConfigMap checkout-env written by argocd-controller (key PAYMENTS_URL) — score 0.43, last-writer
3. **02:13:20** OOMKilled, exit 137, restarts 3 (pod checkout-7c9d-x2) — score 0.24, exact

## Timeline

| Time | Kind | Object | What | Confidence |
| --- | --- | --- | --- | --- |
| 01:58:33 | hpa | checkout | scaled 6 -> 3 | exact |
| 02:09:10 | configmap | checkout-env | written by argocd-controller (key PAYMENTS_URL) | last-writer |
| 02:12:41 | rollout | checkout | image app 1.8.2 -> 1.9.0, revision 14 | exact |
| 02:13:20 | pod | checkout-7c9d-x2 | OOMKilled, exit 137, restarts 3 | exact |
