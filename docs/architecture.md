# Architecture

What pejla is for: see the goal in the [README](../README.md#goal).

Short overview and quick decisions. A decision gets its own
[ADR](adr/template.md) only when it was contested, is expensive to reverse, or
came out of a proof of concept.

## Shape

One Go binary, `pejla`: CLI, CI step and possibly an MCP server over stdio. They
share the same analysis code. An optional server (`pejla serve`) stores metrics in
Postgres for org-wide views.

## Quick decisions

| Decision | Why |
|---|---|
| git CLI as a subprocess, no go-git | 10-13x faster and 3-4x less memory in our test; go-git has open clone-memory and log bugs |
| Go parsed with `go/ast`, other languages with tree-sitter in-process | [ADR 0001](adr/0001-parse-go-with-go-ast.md). Same smell definitions across languages; tree-sitter needs cgo |
| If we build MCP: stdio, in the same binary | The agent already has the working tree; nothing is uploaded |
| Review lists every problem in touched functions; only new or worse ones fail | [ADR 0002](adr/0002-review-lists-all-problems.md). The goal is healthy code, not small diffs. Old problems are shown without blocking a one-line fix |
| Files ranked by churn x complexity; the 1-10 score is for people, agents get the list | [ADR 0003](adr/0003-hotspots-rank-score-does-not.md). The score did not find later fixes better than file size |
| Existing linters find the problems; pejla adds before/after, history, score, UI and a skill for agents | [ADR 0004](adr/0004-wrap-existing-linters.md). Our own checks gave agents nothing extra; the skill gave better code for less money |
| No way to ignore a finding | [ADR 0002](adr/0002-review-lists-all-problems.md). An agent would use it instead of fixing the code |
| PR gate compares functions at merge-base and head | No baseline file to maintain; does not depend on the score |
| Functions matched by receiver/class + name + parameters, not line | Lines shift when code is added above |
| Proofs of concept run locally with `go build` on linux/amd64; no CI or releases | The only platform in use. GoReleaser when we start releasing |
| Auto-update on by default, opt-out, signature verified, off in CI | Easy to stay current; CI pins a version (e.g. with Renovate) |

## Open, settled by [proofs of concept](poc/README.md)

- Can linters give before/after for every function, in more than one language? If not, we keep measuring Go ourselves.
- How to add up a score for a whole repo.
- Server ingest: leaning towards CI pushing metrics, so the server never sees code.
- Scala counting rules.
- Whether to store commit author identity (ownership views) on the server.
