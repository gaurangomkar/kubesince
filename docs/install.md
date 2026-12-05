# Install

## go install

```
go install github.com/gaurangomkar/kubesince/cmd/kubesince@latest
```

The module wants Go 1.22.

## Release archive

Download the archive for your OS and architecture from the GitHub release. Unpack it. Both `kubesince` and `kubectl-since` are in there, plus the README and the licence. Put the directory on `PATH`.

`kubectl since deploy/checkout -n shop` runs the same binary under the kubectl plugin name.

## Container

```
docker run --rm -v "$HOME/.kube:/.kube:ro" ghcr.io/gaurangomkar/kubesince:latest deploy/checkout -n shop
```

The image is `gcr.io/distroless/static-debian12:nonroot` with one static binary. It runs as `nonroot`.

## krew

Not published yet. `.krew.yaml` in the repo root is the plugin manifest for the name `since`. After a release, copy the sha256 values out of `checksums.txt` and open a pull request against [krew-index](https://github.com/kubernetes-sigs/krew-index). This repo does not open that pull request for you.
