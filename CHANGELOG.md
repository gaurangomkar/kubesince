# Changelog

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

### Added

- `kubesince` reads a workload and a time and prints a ranked timeline of what the cluster still remembers.
- Sources: ReplicaSet and ControllerRevision diffs, managedFields last writer, Events and pod terminations, HPA and node changes, Helm release Secrets, Argo CD and Flux, optional GitHub deployments and merged pull requests.
- Output formats: table, timeline, markdown, json. `--explain` prints the score factors.
- `kubesince sources`, `kubesince rbac`, `kubesince version`, `kubesince completion`.
- Read-only ClusterRole and Role in `deploy/rbac.yaml`.
