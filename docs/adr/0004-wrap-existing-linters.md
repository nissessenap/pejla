# 0004: Use existing linters to find problems; pejla adds before/after, history, score and UI

- Status: accepted. Changed by [ADR 0005](0005-measure-the-basics-ourselves.md): pejla measures the four basics itself
- Date: 2026-12-22

## Context

CodeHealth gives agents its own checks. We asked if ours give an agent more than the linters a
language already has. If not, another linter is only more to maintain, and one the community
did not ask for.

## Decision

- Problems come from existing linters. We write a check only where no linter has one.
- pejla turns their output into one format and adds what they lack: new, worse or existing
  compared with the base, history and hotspots, a score for people, and the UI.
- It ships a setup with limits for complexity, length, nesting and arguments, and a check for
  duplicated code, switched on. Default linters are not enough.
- First candidate for a check of our own: several separate blocks of logic in one function
  (CodeHealth calls it "bumpy road"). We found no Go linter for it.
- It ships a short skill for agents: healthy code is a goal, clean up before you add, what is not
  a fix. Cleaning up goes in its own commit, before the feature.
- Larger refactorings go one file at a time, one kind of change per commit, checked after each. A
  playbook in the repo collects the recipes that work there, and what did not. It is a text file.
- A good score says nothing about behaviour. Without good tests, a large refactoring needs old and
  new code run on the same input. The skill should say so (it does not yet); pejla does not do it.
- No MCP for now. All agents used the command line without trouble.

## Evidence

PoC 4, branch `poc/4-agents`: cobra, a feature and a refactoring, one run each per setup, same
model. Problems counted by `gocyclo` and an independent count. Grades by fresh agents that did not
know the setup.

| Setup | Problems left, feature / refactor | Grade, feature / refactor |
|---|---|---|
| Default linters | 3 / 1 | 6.5 / 7 |
| Plus complexity linters | 0 / 0 | 8 / 8 |
| Plus pejla | 0 / 0 | 7 / 7.5 |
| Complexity linters and skill | 0 / 0 (1 in a test) | 7.5 / 8.5 |
| pejla and skill | 0 / 0 | 8 / 8 |

- All 10 passed the tests, the hidden ones too. The reviewers found no change in behaviour, in
  300,000 random command lines per version and 4.3 MB of generated docs.
- With limits, agents split a function of complexity 52 into functions with one clear job, not
  into arbitrary pieces. Without, the agent added a branch to it and reported 0 issues.
- `golangci-lint --new-from-merge-base` misses a function that gets worse when its first line did
  not change. pejla reports it as new or worse.

What CodeHealth finds that limits do not, from CodeScene's
[refactoring of Street Fighter III](https://github.com/codescene-research/3sx):

- lizard, an open source tool, confirms the result: functions over a limit in the game code went
  from 9.5% to 0.1%.
- Of 384 files that CodeHealth marked down before, limits on complexity, length, nesting and
  arguments flag 303. More than half of the other 81 are scripts for computer opponents. In the
  one folder of those we checked, 83% was duplicated.
- 92% of their 2,669 refactoring commits touch one code file. Their
  [playbook](https://github.com/codescene-research/3sx/blob/main/docs/refactoring/PLAYBOOK.md) is public.

We refactored three of the same files with open source checks only, one run per file and setup.
Averages of 6 blind grades, two reviewers per file:

| Setup | Functions over a limit (44 before) | Readable | Easy to change |
|---|---|---|---|
| Nothing but safety rules | 41 | 6.9 | 6.2 |
| Linter and duplication check | 0 | 7.4 | 7.2 |
| The same, plus skill and playbook | 0 | 7.9 | 8.2 |

- All six reviewers put the last one first. No version changed behaviour, in 256,090
  comparisons per run of the test (all three files together). CodeScene's version of one file did, with a perfect score.
- Without a linter, agents removed the worst but stopped early and left copies. They chose the best
  names, which no linter asks for.

Cost and time per run, same model. The skill made the linter setup cheaper in all five comparisons:

| Task | Linter | Linter and skill | Change |
|---|---|---|---|
| cobra, feature | $1.64, 5.1 min | $1.19, 3.6 min | -27% |
| cobra, refactor | $1.31, 3.8 min | $1.03, 3.1 min | -21% |
| `hitcheck.c` | $6.23, 14.6 min | $5.15, 12.7 min | -17% |
| `cmd_main.c` | $6.38, 14.7 min | $4.29, 10.0 min | -33% |
| `bg.c` | $4.40, 11.3 min | $3.45, 8.2 min | -22% |

The C files also had the playbook. With pejla instead of linters, the skill did not change the cost.
Default linters alone were cheapest on cobra ($0.53 and $0.87), because that agent did less.

## Consequences

- We translate the output of each linter, and depend on what it reports.
- Limits make agents clean up more than asked: about 420-530 added lines for the feature, against 120.
- [ADR 0001](0001-parse-go-with-go-ast.md) has us measure Go ourselves. It stands until we have
  tried: linters report only what is over the limit, some only as text, so before/after means
  running them on both versions and matching functions.

Limits: one run per box, one well-known repo, one model, Go and C only. The reviewers are the same model. Grades one point apart may be
chance. The trial had no large old codebase, where telling old problems from new matters most. The
skill was always in the prompt; a real skill is read only when the agent thinks it is relevant.

## Alternatives

- Our own checks for every language: no gain for the agent here, and the most to maintain.
- Only a linter config and a skill, no pejla for agents: enough for a repo without old problems.
