# Security model

kubesince is a client. It does not install a component, open a port, or keep a watch.

## Reads

The HTTP transport allows GET and HEAD. Any other method returns an error before the request is sent. A GET with `watch=true` is refused too.

Sources call get and list. They do not call create, update, patch, delete, exec, or port-forward.

## Secrets

Secret objects are listed and fetched with the metadata client (`PartialObjectMetadata`). That response has no `data` and no `stringData`. Field-manager lines can name a key (`key TOKEN`). They cannot print the value, including when `--show-values` is set.

Helm release Secrets are the exception. The release payload is gzip of a JSON document that contains values and the rendered manifest. Decoding unmarshals into `releaseDoc` in `internal/source/helm/decode.go`. That struct has fields for name, version, namespace, status, deploy times, and chart metadata. It has no field for values, manifest, or config. `encoding/json` drops the rest. `TestReleaseStructHasNoValues` walks the struct with reflection and fails if one of those fields appears. `TestRedaction` puts a sentinel in a Helm values blob, a ConfigMap, an env var, and a Secret, and checks that none of the four output formats contain it unless `--show-values` is on, and that `--show-values` still does not contain the Secret or the Helm values.

## Everything else

Env values and ConfigMap values are not copied into event details by default. A diff says `env FOO changed` or names the key. `--show-values` truncates non-Secret values to 40 bytes. Command and args follow the same rule, because they sometimes contain tokens.

GitHub tokens are read from `GITHUB_TOKEN` or `GH_TOKEN` and sent as `Authorization: Bearer`. They are not written to stdout, stderr, or the event.

The report can still surprise you. A manager name, a repo URL, a probe host, or an image reference is metadata and is shown. Do not pipe the report into a place where those names are sensitive without reading it.
