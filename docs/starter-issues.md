# Starter issues

These are the first problems worth picking up. Each one is small enough to land alone. If GitHub issues are open, they should match this list. Labels: `good first issue`, `help wanted`, plus the area named below.

1. **`--since-last-deploy`** (cli). Set `--at` to the newest rollout time of the target so the user does not have to type a timestamp. Start in `internal/cli/run.go` after the subject is resolved, and read the newest workload event from `internal/source/workload`. Done when `kubesince deploy/checkout --since-last-deploy` uses that timestamp and a test covers a target with no revisions.

2. **`kubernetes.io/change-cause`** (source/workload). ReplicaSets often carry this annotation. Show it on the rollout line. Start in `internal/source/workload/workload.go`. Done when a revision with the annotation prints the cause, and one without it does not invent one.

3. **Karpenter** (source). Read `NodeClaim` creation and disruption events through the dynamic client. Do not import the Karpenter module. Start from `internal/source/gitops` for the unstructured list, and `docs/writing-a-source.md` for the interface. Done when a NodeClaim created inside the window for a node that ran the pods shows up, and a missing CRD prints one line and exits 0.

4. **`--from-alert`** (cli). Read `startsAt` from an Alertmanager alert URL or a JSON file and use it as `--at`. Start in `internal/model/time.go` and `internal/cli/root.go`. Done when a file with one alert sets the incident time, and a file with no `startsAt` is a usage error.

5. **StatefulSet partition and `updateRevision`** (source/workload). The ControllerRevision diff does not mention `spec.updateStrategy.rollingUpdate.partition`. Add it. Start in `internal/source/workload/diff.go`. Done when a partition change is its own clause in the summary and a test fixture shows `partition 0 -> 2`.

6. **CronJob and Job** (source). Batch workloads have no ReplicaSet. A source should list Jobs owned by the CronJob and use the job's start time. Done when `kubesince cronjob/nightly` prints one line per job in the window, and a bare name still prefers Deployments.

7. **Homebrew tap** (release). Publish a tap and add the install command to `docs/install.md`. Done when `brew install` from that tap produces the same `kubesince version` as the GitHub archive. This repo does not create the tap.

8. **`--format html`** (render). One self-contained HTML file for a postmortem, using the same `render.Report` as markdown. Start in `internal/render`. Done when a golden file exists and the HTML contains no Secret value from the redaction fixture.

9. **Flagger and Argo Rollouts** (source). Canary and analysis runs are a common cause and they are not in the ReplicaSet diff. Use the dynamic client. Done when a Rollout revision inside the window is an event, and a missing CRD does not fail the run.

10. **Windows** (ci). Check path handling and color. `isTerminal` in `internal/cli/run.go` uses `ModeCharDevice`, which is uneven on Windows consoles. Add a Windows test run to `.github/workflows/ci.yml` beyond `go build`. Done when `go test` runs on `windows-latest` and `--no-color` is covered there.

11. **OpenTelemetry deploy markers** (source). Read `deployment.*` resource attributes from Prometheus `target_info`. This is a new optional source with its own base URL flag. Done when a `target_info` sample inside the window becomes a `deploy` event, and a Prometheus that is down is a warning.

12. **Shell completion for `--sources` and names** (cli). Cobra already emits a shell script via `kubesince completion`. The flag values and the workload names are not completed. Start in `internal/cli/root.go`. Done when `kubesince --sources <tab>` lists the built-in source names, and completion still works with no cluster (names can be empty).
