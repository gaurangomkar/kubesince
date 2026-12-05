# Contributing

This is a side project. Expect a reply in a few days, not the same afternoon.

## Build and test

```
make build
make test
make lint
```

`make test` runs `go test -race ./...`. `make lint` runs golangci-lint. `make snapshot` runs goreleaser in snapshot mode. `make e2e` needs kind and is the script in `hack/e2e.sh`. `make docs-check` checks that the README sample and the files in `examples/outputs` still match the golden fixture.

Go 1.22. CGO stays off.

## Adding a source

Read [docs/writing-a-source.md](docs/writing-a-source.md). It has the interface and a full example. Add the constructor in `internal/source/builtin/builtin.go`, a row in `docs/sources.md`, and a line in `CHANGELOG.md`.

## Commits

[Conventional commits](https://www.conventionalcommits.org/), lower case after the type.

```
feat(source): read pod disruption budgets
fix(rank): do not collapse events from different objects
```

A body is for the why, when the subject line is not enough. Do not add a "fix typo" commit for something the same branch just introduced. Amend or fix it up before pushing.

## Scenario fixtures

`testdata/scenarios/*.yaml` is a header document plus Kubernetes objects. The test in `internal/scenario` loads them into fake clients, runs the real pipeline, and compares the table to `testdata/scenarios/golden/`. `wantTop` is a substring of the first suspect line. `forbid` is a list of strings that must not appear. That is how the redaction checks stay attached to a story.

Regenerate with:

```
go test ./internal/scenario/ -update
```

Read the diff. A golden that suddenly contains a Secret value is a failed change, not a fixture update.

## What a good pull request looks like

- Tests for the behaviour you changed. Table tests where the inputs are a list.
- Docs if a user can see the change. Ranking numbers, flags, and sources are documented.
- A changelog line under Unreleased.
- No Secret value, env value, or ConfigMap value in the output unless `--show-values` is on, and `--show-values` still must not print Secret data or Helm values.

## CI

GitHub Actions run vet, golangci-lint, `go test -race`, a build on linux, macOS and Windows, and a goreleaser snapshot. Third-party actions are pinned to a major version. Dependabot opens a weekly pull request to move them. The kind end-to-end job is manual and nightly. It is not on the pull request path.

## Conduct

[CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md). Security reports go through GitHub private vulnerability reporting. See [SECURITY.md](SECURITY.md).
