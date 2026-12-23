# Agent trials

Do agents write better code with limits, with a skill, or with both? Two trials in December 2026. Finished code
was graded blind, 1-10, by agents of the same model that wrote it. One run per setup, so differences of a point may be chance.

## Go: cobra, one feature and one refactoring

| Setup | Problems left, feature / refactoring | Grade, feature / refactoring |
|---|---|---|
| Default linters | 3 / 1 | 6.5 / 7 |
| Plus limits on complexity, nesting, length, arguments | 0 / 0 | 8 / 8 |
| Our own checks instead | 0 / 0 | 7 / 7.5 |
| Limits and skill | 0 / 0 (1 in a test) | 7.5 / 8.5 |
| Our own checks and skill | 0 / 0 | 8 / 8 |

- Existing linters with limits did as well as our own checks.
- With limits, agents split a function of complexity 52 into functions with one clear job. Without, the agent added a branch to it.
- With linters, the skill made the work 21-27% cheaper here, and 17-33% cheaper in C, where a playbook was added too.
- All versions passed the tests.

## C: three files from Street Fighter III

From CodeScene's [public refactoring](https://github.com/codescene-research/3sx).

| Setup | Functions over a limit (44 before) | Readable | Easy to change |
|---|---|---|---|
| Nothing but safety rules | 41 | 6.9 | 6.2 |
| Linter and check for copies | 0 | 7.4 | 7.2 |
| The same, plus skill and playbook | 0 | 7.9 | 8.2 |

- All six reviewers put the last one first. None of our versions changed behaviour in 256,090 comparisons.
- CodeScene's version of `hitcheck.c` did change behaviour, with a perfect score. A good score says nothing about behaviour.

## Scala: three files from GitBucket

| Setup | Readable | Easy to change | Average rank of 5 | Other files changed | Cost |
|---|---|---|---|---|---|
| Skill only | 7.8 | 7.5 | 2.0 | 0 | $10.43 |
| Skill, playbook and list, at most 7 arguments | 7.6 | 7.5 | 2.2 | 11 | $9.76 |
| Skill, playbook and list, at most 4 | 7.3 | 7.1 | 2.7 | 27 | $19.59 |
| List only, at most 4 | 6.6 | 6.4 | 4.0 | 27 | $13.52 |
| List only, at most 7 | 6.2 | 5.8 | 4.2 | 11 | $8.15 |

- The skill made the largest difference. The limit on arguments mostly changed the cost, and how many callers had to change.
- With the skill, at most 7 gave better code in two files and worse in the third. That file of 1,540 lines was not split.
- The list had no rule for file length, though all three files were over 600 lines. So setups with a list were
  weaker than they should have been.
- What reviewers missed most was not on the list: near copies, and files that mix subjects.
- All 18 versions passed the full test suite.

## Not tested

- The skill alone in C, or the current skill's playbook section on its own.
- Asking for the goal of the refactoring first.
- A large, old code base.
