# 0002: Review lists every problem in touched functions, and fails on new or worse

- Status: accepted. Changed by [ADR 0005](0005-measure-the-basics-ourselves.md): a person can accept a problem
- Date: 2026-12-22

## Context

The [goal](../../README.md#goal) is healthy code that people and agents can work in. PoC 2 first
tried to report only what a human reviewer would want to hear. 76% of the findings were called
noise, and tuning that away would have hidden real problems, so the question was changed.

## Decision

`pejla review --base <ref>` compares the merge-base with the working tree. For every function
whose code or parameters changed, it lists each metric over its threshold as `new`, `worse` (by
any amount) or `existing`. Exit 1 on new or worse, 0 on only existing, 2 on any error.

- Starting thresholds: cyclomatic 9, nesting 4, 5 arguments, 80 lines.
- Functions are matched by receiver type + name + parameters, then without parameters, in the
  same file and then the same directory; last by identical body. No match means `new`.
- Moving, renaming, reformatting or commenting a function does not touch it.
- There is no way to ignore a finding. The goal is code without problems, and an agent told to
  make the check pass would take the easy way out. `//gocyclo:ignore` has no effect in any command.
- Not a comment per finding on pull requests. People get a summary; agents get the full list.

## Evidence

`make poc-2` on branch `poc/2-review`: caddy, cli, hugo and prometheus, 50 old commits.

- 80 of 80 made-up worse changes found; 140 of 140 harmless ones quiet.
- 534 findings (75 new, 146 worse, 313 existing) equal an independent count. Before the last
  fixes, a skeptic also compared 4,640 findings on 500 commits without a difference.
- A fresh agent checked 40 findings against the code: 40 correct.
- Median review of one commit about 50 ms.

## Consequences

- A one-line fix in a bad function passes, but shows what is wrong there.
- An old function that grows by one branch fails. That is intended. Whether agents then improve
  the code or only satisfy the number is for PoC 4.
- A type that is renamed, or a function moved to another directory and edited, is reported as new.

For the real implementation:

- One entry per function with all its metrics, so `existing` on one can't hide `worse` on another.
- Say where and why: the deepest line, and what adds most to the count.
- Count code lines, not comments and blank lines. Today deleting comments gets a function under 80.
- Closures inside package-level values, such as `&cobra.Command{Run: func...}`, are not listed.
  Five in the pinned repos are over a threshold and invisible.
- Say what was skipped: symlinks, `testdata`, `_` directories, unreadable directories.
- `git diff` runs clean filters from the repo's config, which can run a command or hide a change.
  Turn them off, and refuse a `core.worktree` that points elsewhere.
- CI must set the base itself. An agent can otherwise commit and compare with its own commit.

Splitting a function in meaningless parts, or packing arguments in a struct, gets past any metric.

## Alternatives

- Ignore comments: possible later. CodeScene has
  [`@codescene(disable:"...")`](https://codescene.io/docs/guides/technical/code-health.html) for one
  function and a rules file per repo or folder. It shows both, and advises to be restrictive. If
  we add it: one metric at a time, a required reason, and always shown in the output.
- Only report large growth: 9% noise on the commits it was tuned on, but bad code stays unseen.
- Fail on existing problems too: every small fix in old code becomes a refactoring.
- A baseline file: has to be maintained, and the merge-base gives the same answer.
