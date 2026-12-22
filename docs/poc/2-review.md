# PoC 2: `pejla review`

**Question:** can we show every problem in the functions a change touches, and reliably tell
new and worse from what was already there?

The [goal](../../README.md#goal) is healthy code, so a problem counts however small the change was.

## Build

`pejla review --base <ref>`: find the merge-base, analyze touched files before and after,
match functions, report the problems in touched functions. Text and JSON output.

- A function is touched if it is new, or its code or parameters changed. Moving, reformatting
  or editing comments does not touch it.
- Every metric over its threshold is reported as one of:
  - `new`: it was not over before, or the function is new
  - `worse`: it was over and went up, by any amount
  - `existing`: it was over and stayed the same or went down
- Thresholds: cyclomatic 9, nesting 4, more than 4 arguments, 80 lines.
- Functions matched by receiver + name + parameters, then receiver + name, then identical body.
  A function that is both renamed and edited counts as new.
- Exit codes: 0 nothing new or worse, 1 something new or worse, 2 error.

Not included: score, baseline file, duplication, GitHub integration.

## Test data

**Made-up changes.** Scripted edits to functions from the PoC 1 repos, at least 20 of each:

- Worse: add branches past a threshold, add nesting, add arguments, grow length.
- Harmless: move within a file, move to another file, rename, reformat, edit comments,
  add code above the function, make a function simpler.

**Old commits.** 50 changes from caddy, cli, hugo and prometheus (pins in PoC 1).
A script with a fixed seed picks first-parent commits from the last two years that change
non-test Go functions. Each is reviewed as `parent` against `commit`. All local.

## Pass

- Made-up worse changes: all reported as `new` or `worse`, on the right function and metric.
- Made-up harmless changes: nothing `new` or `worse`, exit 0.
- Old commits: the findings equal an independent count with `go/ast`: none missing, none extra,
  same kind and same values before and after.
- Old commits: a fresh agent that did not build the tool reads 40 random findings against the
  code, at least 15 of them `new`. None is wrong about what happened.
- Unparsable file, missing base or shallow clone without the merge-base: exit 2, never 0.
- Median review of one commit under 1 s.

## Kill

More than 2 of the 40 are still wrong after one round of fixes, measured on 40 new findings.

## You judge

10 random findings, 5 of them `new`. Is each one correct, and does it tell you what to fix?

## History

The first version only reported what got worse and asked if a human reviewer would want each
comment. Two agents called 178 of 234 findings on 50 old commits noise (76%), mostly small
growth in functions that were already too big. That says review should not post every finding
as a PR comment for people. It was the wrong test for the goal, so it was replaced on 2026-12-22.

## ADR

Gate rule and thresholds.
