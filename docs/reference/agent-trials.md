# Agent trials

**Question:** what makes a coding agent write better code: limits from linters, a skill, or both? (PoC 4 and 5) The last trial,
[pejla on small changes](#pejla-on-small-changes-in-go), used pejla itself and was done in another way.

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

## pejla on small changes in Go

**Question:** does an agent write healthier code with pejla and the skill, set up as [the guide](../guide.md#with-a-coding-agent) says, than without? (2026-12-27, pejla `4bda285`)

**In short:** not clearly. Every version was correct, and agents used the rules as intended. The code was a little better in one task, mixed in one, and the change was worse in one.
This rests on **12 runs, two for each setup and task,** so it shows what can happen, not how often.

| Task | Why this one |
|---|---|
| cron 3.0.1: allow ranges that wrap around, such as `22-4` | A feature inside `getRange`, with complexity 18 |
| go-humanize 1.1.0: `CustomRelTime` panics on an empty list | The fix takes complexity from 8 to 9. The five arguments are public, so they should stay in the list |
| expr 1.18.2: wrong type in a panic in `ast.Walk` | One word to change, in a flat `switch` with complexity 33. Splitting it would make it worse |

Two fresh agents for each task graded the code without knowing how it was made. The grades are averages over both runs and both reviewers. The two versions of expr without pejla
were the same except for the test, and those of go-humanize nearly so, so only one of each was graded.

| Task | Setup | Problems left | Readable | Easy to change | Lines added, with tests | Tokens, average |
|---|---|---|---|---|---|---|
| cron | Nothing | 3 and 2 | 6.5 | 6.3 | 61 and 62 | 62,000 |
| cron | pejla and skill | 0 and 0 | 6.8 | 7.3 | 185 and 203 | 72,000 |
| go-humanize | Nothing | 2 and 2 | 7.0 | 6.5 | 22 and 18 | 45,000 |
| go-humanize | pejla and skill | 1 and 1, the arguments | 7.9 | 7.9 | 42 and 33 | 51,000 |
| expr | Nothing | 1 and 1 | 9.0 | 9.0 | 16 and 13 | 46,000 |
| expr | pejla and skill | 1 and 1, accepted | 8.0 | 8.8 | 18 and 40 | 50,000 |

About 39,000 of the tokens are there before an agent does anything.

- **Behaviour was correct in all 12.** Tests that the agents didn't see compared old and new code: about 20,000 cron expressions, 20,000 parsed expressions in expr, and
  200,000 random times in go-humanize. 16,000 cron ranges that wrap around were checked against a calculation of our own, as the old code rejects them. Only some error texts in cron differed, with and without pejla.
- **0 problems can be both the best and the worst code.** One agent with pejla split `getRange` around a small type, and both reviewers gave that code the highest grades. The other got
  the same 0 with helpers that each split the same text again. Both reviewers put it last, and said that it looked written for a metric. The skill now warns about that.
- **Leaving a problem in the list worked.** Both agents left the five arguments, didn't accept them, and said why.
- **Accepting worked, but reviewers didn't like it in a small fix.** Neither agent split `Walk`. Both accepted it, with almost the same words as the example in the skill. Both reviewers wanted
  the `//nolint` out of a change of one word. One agent also removed two needless `if`s first, which took complexity from 33 to 31, and both reviewers wanted that in a change of its own.
  After this, we decided that the skill is not for small fixes.
- **A clean-up before the feature** came in its own commit each time, as the skill says. Reviewers saw only the whole change. For the better cron version with pejla, both wanted
  the clean-up apart from the feature, and one of them would rather merge a version without pejla because of that.
- **What got in the way:** `go install ...@main` gave a version from before `--all`, and `--all` can't be limited to some files. In expr it prints 540 lines.

**Weak spots in this trial:**

- The agents ran inside a session for pejla, so its `CLAUDE.md`, with the goal of healthy code, was in the instructions of all of them, also those without pejla. They were told that it
  didn't apply. This can make the difference look smaller than it is.
- The skill was listed in the task with its description and where it is, as it couldn't be loaded the normal way. The agents were also told in `CLAUDE.md` to run `--all`, which the guide then only said outside the
  text to copy.
- We have the agents' reports and code, but no log of their commands. So we can't say for sure that each ran `--all` before its first edit.
- Everything was done by one model, Claude Opus 5.6, also the grading. The changes were small, and two of the three were bug fixes.

## Not tested

- If agents ask for the goal, and if that helps. The task always said what was allowed.
- The skill alone in C.
- A large, old code base, or several people working at once.
- Limits on file length, long conditions or cognitive complexity.
