# Kind demo

This is the same loop as `hack/e2e.sh`, written out so you can watch it.

You need kind, kubectl, and a built binary (`make build`).

```
kind create cluster --name kubesince-demo
kubectl apply -f hack/e2e/app.yaml
kubectl -n shop rollout status deploy/checkout --timeout=180s
```

The deployment is one nginx container. Break it:

```
kubectl -n shop set image deploy/checkout app=nginx:this-tag-does-not-exist
```

Wait until a new ReplicaSet exists. The pods will not become Ready. That does not matter. The ReplicaSet's creation time is the change.

```
./bin/kubesince deploy/checkout -n shop --window 1h --no-color
```

The top suspect should name `nginx:this-tag-does-not-exist`. `kubesince sources` on this cluster will say that Argo CD, Flux, and GitHub are not available. The image line does not need them.

```
kind delete cluster --name kubesince-demo
```

`hack/e2e.sh` does this and greps the output. It is not run on pull requests. The workflow is manual and nightly.
