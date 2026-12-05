# Using this during an incident

Take the alert's start time and pass it as `--at`. Alertmanager's `startsAt` is RFC3339.

```
kubesince deploy/checkout -n shop --at 2026-12-05T02:14:00Z --explain -o markdown
```

The markdown is meant to be pasted into the incident channel or the postmortem doc. It has the target, the window, the top suspects, and a table. It does not include Secret values.

If you want the raw events for a tool to read, use `-o json`. Scores, relations, and the rule names are on each object.

A few habits that keep the output honest:

- Set `--at` to when the user-facing failure started, not to when someone opened the incident channel. Fixes people applied after the start show up tagged `after` and stay near the bottom.
- If the page fired and the bad pod had already been OOM-killed, the kill may fall inside the 30s grace window and get halved. That is deliberate. Look at the line anyway. It is still on the timeline.
- Run `kubesince sources` once on a new cluster so you know which optional signals are missing before you are on a bridge.
- Paste the markdown, then write one sentence under it about what you believe. The tool will not do that sentence for you.

The kind demo in [examples/kind.md](../examples/kind.md) is the same loop against a cluster you can break on purpose.
