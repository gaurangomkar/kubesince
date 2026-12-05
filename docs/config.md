# Config

Flags override the file. The file overrides the built-in defaults.

Search order:

1. `--config PATH`. A missing file is an error.
2. `./.kubesince.yaml`
3. `$HOME/.kubesince.yaml`
4. Defaults, if neither file exists.

A sample with every key set to its default is `examples/kubesince.yaml`.

| Key | Type | Default | Flag |
|---|---|---|---|
| `namespace` | string | kubeconfig context, then `default` | `-n`, `--namespace` |
| `context` | string | current context | `--context` |
| `window` | duration | `2h` | `--window` |
| `after` | duration | `15m` | `--after` |
| `grace` | duration | `30s` | |
| `halfLife` | duration | `20m` | |
| `collapse` | duration | `60s` | |
| `minScore` | float | `0.1` | `--min-score` |
| `top` | int | `3` | `--top` |
| `sources` | list of strings | all | `--sources` |
| `showValues` | bool | `false` | `--show-values` |
| `noColor` | bool | `false` | `--no-color` |
| `output` | `table`, `timeline`, `markdown`, `json` | `table` | `-o`, `--output` |
| `githubRepo` | `owner/name` | empty | `--github-repo` |
| `rollbackMultiplier` | float | `0.3` | |
| `undoneMultiplier` | float | `0.5` | |
| `restartWeight` | float | `0.5` | |
| `afterWeight` | float | `0.15` | |
| `graceMultiplier` | float | `0.5` | |
| `weights.scope.*` | float | see [ranking](ranking.md) | |
| `weights.kind.*` | float | see [ranking](ranking.md) | |
| `weights.confidence.*` | float | see [ranking](ranking.md) | |

Durations use Go's syntax: `90m`, `1h30m`, `30s`.

`weights` merges. Setting `weights.kind.scale: 0.5` leaves the other kind weights at their defaults.

`GITHUB_TOKEN` or `GH_TOKEN` is read from the environment. Do not put a token in the file.

`NO_COLOR` (any non-empty value) turns color off, same as `--no-color`. Color is also off when stdout is not a terminal. JSON and markdown are never colored.

There is no `at` key. Pass `--at` on the command. An empty `--at` means now.
