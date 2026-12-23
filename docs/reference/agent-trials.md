# Agent trials

**Question:** what makes a coding agent write better code: limits from linters, a skill, or both? (PoC 4 and 5)

## How we did it

- **Same start for every setup:** same commit, task and model (Claude Opus 5.6). Only the tools and instructions differed. One run for each setup.
- **Closed off:** no personal settings or other skills, and only a few allowed commands. The Go runs had no network for Go modules, and no git history to find the
  real solution in.
- **The skill was always in the instructions.** A real skill is only read when the agent thinks it fits.
- **Limits:** complexity at most 8, nesting 3, arguments 4, 79 lines in a function, and no copied blocks where stated.
- **Behaviour** was checked with tests that the agents didn't see, or by comparing old and new code.
- **Grades from 1 to 10** by fresh agents. In C and Scala there were two for each file, and grades for "readable" and "easy to change". The versions were called P, Q, R and so on, in mixed
  order. The reviewers followed the three hardest functions through every version and imagined fixing a bug and adding a feature.

A difference of one point may be chance.

## Go: cobra

**Tasks:** add an option for shell completion, inside `getCompletions`, with complexity 52, and refactor the `doc` folder. Start: the commit before `6dec1ae`.

| Setup | Problems left, feature / refactoring | Grade, feature / refactoring | Cost, feature / refactoring |
|---|---|---|---|
| Default linters | 3 / 1 | 6.5 / 7 | $0.53 / $0.87 |
| Linters with limits | 0 / 0 | 8 / 8 | $1.64 / $1.31 |
| Our own checks instead | 0 / 0 | 7 / 7.5 | - |
| Linters with limits, and skill | 0 / 0 (1 in a test) | 7.5 / 8.5 | $1.19 / $1.03 |
| Our own checks, and skill | 0 / 0 | 8 / 8 | - |

- Linters with limits did as well as our own checks.
- With limits, agents split `getCompletions` into functions with one clear job. Without, the agent added a branch to it.
- With limits the feature took 420-530 added lines, against 120.
- All ten versions passed the tests, also the hidden ones.

## C: three files from Street Fighter III

`hitcheck.c`, `cmd_main.c` and `bg.c`, from [the code before CodeScene's refactoring](https://github.com/codescene-research/3sx-baseline) (`17d47de7`). Limits and copies came from lizard. Each
file got a new agent. In the full setup the playbook went along from one file to the next. The game can't be run without its data, so old and new functions were run on the same random
input and compared.

| Setup | Functions over a limit (44 before) | Readable | Easy to change |
|---|---|---|---|
| Nothing but safety rules | 41 | 6.9 | 6.2 |
| Linter and check for copies | 0 | 7.4 | 7.2 |
| The same, plus skill and playbook | 0 | 7.9 | 8.2 |

- All six reviewers put the last one first. It was also 17-33% cheaper than the linter alone: $12.89 against $17.01 for the three files.
- None of our versions changed behaviour, in 256,090 comparisons.
- [CodeScene's version](https://github.com/codescene-research/3sx) of `hitcheck.c` did, with a perfect score: a `goto` out of two loops had become a `return` out of one. A
  good score says nothing about behaviour.

## Scala: three files from GitBucket

`WebHookService`, `MergeService` and `JGitUtil`, 3,349 lines. Agents could change arguments if they updated every caller, but had to keep the names of public functions. We added 15 tests for
the merge code first.

| Setup | Readable | Easy to change | Average rank of 5 | Other files changed | Cost |
|---|---|---|---|---|---|
| Skill only | 7.8 | 7.5 | 2.0 | 0 | $10.43 |
| Skill, playbook and list, at most 7 arguments | 7.6 | 7.5 | 2.2 | 11 | $9.76 |
| Skill, playbook and list, at most 4 | 7.3 | 7.1 | 2.7 | 27 | $19.59 |
| List only, at most 4 | 6.6 | 6.4 | 4.0 | 27 | $13.52 |
| List only, at most 7 | 6.2 | 5.8 | 4.2 | 11 | $8.15 |

"Nothing at all" came last in an earlier round, with 6.8 and 5.9.

- **The skill made the largest difference.** The limit on arguments mostly changed the cost, and how many callers had to change.
- **Most of the list was arguments.** Agents fixed complexity, nesting and length without a list. The files had 38 problems at the start. With the skill only, 44 were left, nearly all
  about arguments.
- **With the skill, at most 7 gave better code in two files and worse in the third.** That file of 1,540 lines was not split.
- **The list had no rule for file length,** though all three files were over 600 lines. Setups with a list were weaker than they should have been.
- **What reviewers missed most was not on the list:** near copies, and files that mix subjects.
- Six setups, with "nothing", and three files make 18 versions. All passed the full test suite.

## Old skill against new

The [skill](../../skills/healthy-code/SKILL.md) was then rewritten: it asks what a refactoring should achieve, and says to add missing tests first. We ran both on the same three Scala
files, without a list. Two new reviewers for each file compared them:

| | Readable | Easy to change | Ranked first |
|---|---|---|---|
| Old skill | 7.5 | 7.1 | 0 of 6 |
| New skill | 7.7 | 7.8 | 6 of 6 |

The difference is small, but every reviewer agreed. The text was edited a little after that. Its section on playbooks has not been tested.

## Not tested

- If agents ask for the goal, and if that helps. The task always said what was allowed.
- The skill alone in C.
- A large, old code base, or several people working at once.
- Limits on file length, long conditions or cognitive complexity.
