# PoC 2: `pejla review`

**Question:** can we flag functions a change made worse, with little enough noise that people keep it on?

## Build

`pejla review --base <ref>`: find the merge-base, analyze touched files before and after,
match functions, report new and worsened problems. Text and JSON output.

- Reported: a function that crosses a threshold, or was over it and got worse.
- Starting thresholds: cyclomatic 9, nesting 4, more than 4 arguments, 80 lines.
- Functions matched by receiver + name + parameters. If that fails, an identical body
  counts as a move or rename.
- Exit codes: 0 clean, 1 findings, 2 error.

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

- Made-up worse changes: all flagged, on the right function and metric.
- Made-up harmless changes: 0 findings.
- Old commits: at most 10% of findings are noise. If the 50 give fewer than 30 findings,
  add more commits from the same seed until there are 30.
- Unparsable file, missing base or shallow clone without the merge-base: exit 2, never 0.
- Median review of one commit under 1 s.

Noise means a reviewer would not want the comment. A fresh agent that did not build the
tool labels each finding useful or noise, with a one-line reason.

## Kill

Still above 25% noise after one round of rule changes. A second round must be measured on
50 new commits, not the ones used for tuning.

## You judge

10 random labels. If you disagree with more than 2, the labels are redone.

## ADR

Gate rule and thresholds.
