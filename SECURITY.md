# Security

## Supported versions

The latest minor release. Older tags are not patched.

## Reporting

Use GitHub private vulnerability reporting on this repository:

https://github.com/gaurangomkar/kubesince/security/advisories/new

Do not open a public issue for a vulnerability.

## What counts

Anything that could leak Secret values, or that could make the tool write to a cluster. That includes a decoded Helm release that keeps values or manifests, a `--show-values` path that prints Secret data, a client call that is not get or list, and a watch.

A bad ranking is a bug, not a vulnerability. Open a normal issue.

## What to expect

This is a side project. A first reply within a few days is the goal, not a same-day fix. If the report is a Secret leak or a write, it gets looked at before feature work.
