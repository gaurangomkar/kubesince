# FAQ

**Does it write anything?**
No. The transport rejects every method except GET and HEAD, and it rejects watches. `kubesince rbac` is the full permission set.

**Will it print a Secret?**
Not the value. Key names can appear, because `managedFields` records them. Helm release Secrets are decoded into a struct with no values field. See [security-model.md](security-model.md).

**Why is the top suspect an OOM and not the deploy?**
OOM is weighted like a symptom (0.25), but a symptom 30 seconds before the incident can still beat a scale from 20 minutes ago. `--explain` shows the arithmetic. Raise `weights.kind.oom` only if you want symptoms to rank higher. They usually should not.

**The ConfigMap line says last-writer. Was that the edit that broke it?**
Not necessarily. It is the last time that manager wrote its field set. A later unrelated annotate by the same manager moves the timestamp. The line is ranked below an exact ReplicaSet revision on purpose.

**`kubesince sources` says gitops is not installed.**
The cluster has no Argo CD Application CRD and no Flux CRD. That is a normal result. The rest of the timeline still runs.

**Can I point it at a time from an alert?**
Pass the alert's `startsAt` as `--at`. RFC3339 works. Pasting the markdown output into the incident channel is covered in [using-with-incidents.md](using-with-incidents.md).

**Why did the bad rollout and the rollback both get tagged rollback?**
A revision is a rollback when its template matches the revision two steps back. In a bad, fixed, bad-again loop, both the fix and the re-break match that test. The re-break is newer, so it still ranks first. The tag is there so you can see the rule fired.
