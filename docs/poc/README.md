# Proofs of concept

Each PoC answers one question. In order:

| # | Question | Builds on |
|---|---|---|
| [1](1-analyze-go.md) | Can tree-sitter give correct numbers for Go? Yes, but it rejects valid Go: [ADR 0001](https://github.com/NissesSenap/pejla/blob/a944d6e/docs/adr/0001-parse-go-with-go-ast.md) | - |
| [2](2-review.md) | Can we show every problem in the functions a change touches, and tell new from old? | 1 |
| [3](3-hotspots-score.md) | Do hotspots and a 1-10 score point at the files that get fixed? Not better than file size: [ADR 0003](https://github.com/NissesSenap/pejla/blob/a944d6e/docs/adr/0003-hotspots-rank-score-does-not.md) | 1 |
| [4](4-agent-value.md) | Do agents write healthier code with pejla than with existing linters? No, but limits and a skill help: [ADR 0004](https://github.com/NissesSenap/pejla/blob/a944d6e/docs/adr/0004-wrap-existing-linters.md) | 2 |
| [5](5-wrapper.md) | Can linters give one list of new, worse and old problems, for Go and Scala? Not for the basics, so we measure those ourselves: [ADR 0005](https://github.com/NissesSenap/pejla/blob/a944d6e/docs/adr/0005-measure-the-basics-ourselves.md) | 2, 4 |
| [6](6-server.md) | Does "CI pushes metrics" work for many repos? | 3 |

1-5 are done and 6 was not run. [ADR 0006](../adr/0006-wrap-linters-build-the-rest.md) replaces the ADRs
linked above, and takes over from here.

## Rules for all PoCs

- Everything runs locally on linux/amd64. No CI, no releases, nothing posted to GitHub.
- One command per PoC: `make poc-N`. It prints each criterion with its number and
  pass/fail, and exits 0 only if all pass. `make poc-N QUICK=1` runs a small subset in
  under a minute, for the edit loop.
- Public repos at the commits pinned in the PoC page, cloned to a gitignored cache.
  Running on private code locally is fine; nothing from it gets committed.
- An error, a skipped repo or an empty result is a fail, never a pass.
- Agents may not change criteria, pins, reference tools or expected results to get a pass.
  If one looks wrong, stop and ask.
- All PoC code is throwaway and stays on `poc/*` branches. It never goes to `main`. Later PoCs
  may build on it. One exception, as it is text and not code: the skill for agents from PoC 4 and 5,
  now in [`skills/healthy-code`](../../skills/healthy-code/SKILL.md).
- The real implementation is a clean rewrite from `main`. Whoever writes it, person or agent,
  works from the ADRs, the contracts and the PoC results, and does not read or copy PoC code.
  The branches are kept only so the evidence in the ADRs can be rerun. Before the rewrite, move
  what it needs to `main`: contracts, and test cases as input and expected output.
- Done means: `make poc-N` output, the "you judge" items answered, and an ADR with the
  result, also when the answer is no.
