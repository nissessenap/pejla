# PoC 4: does pejla give an agent more than existing linters?

**Question:** does an agent write healthier code with pejla than with the linters that already
exist? If not, pejla should wrap linters and add what they lack: before/after, history, score, UI.

A small trial to learn from, not proof.

## Compare

| Setup | What the agent gets |
|---|---|
| A | `golangci-lint` with its default linters. None of them checks complexity |
| B | As A, plus its complexity linters: `gocyclo`, `nestif`, `funlen`, `revive` argument-limit |
| C | As A, plus pejla |
| D | As B, plus a skill: healthy code is a goal, how to work, what is not a fix |
| E | As C, plus the same skill |

Limits in B are set as close to pejla's as the linters allow. In all five, one line of standing
instructions says to run the tool and leave no problems in the code you touch. Same model, prompt and limits.
CLI only: no MCP, and the score is not a target ([ADR 0003](https://github.com/NissesSenap/pejla/blob/a944d6e/docs/adr/0003-hotspots-rank-score-does-not.md)).

## Tasks

cobra at the parent of `6dec1ae` (2025-05-31), with the linter exclusions from its own config:

1. **Feature:** commit `6dec1ae`, which adds an option inside `getCompletions` (complexity 54). The agent gets a
   description, not the diff. The commit's tests are hidden and check the result.
2. **Refactor:** bring the non-test code in `doc` to zero problems (5 functions, 8 problems). The existing tests must still pass.

2 tasks x 5 setups = 10 runs. D and E were added while the first 6 ran, before any result was read. No network, and no git history after the start commit.

## Before the first run

pejla must do these, or the trial tests its rough edges and not the idea:

- List all problems in a repo, a directory or a file, worst first, also when nothing changed.
- One entry per function with all its metrics, the line of the deepest nesting, and the largest
  block that could be moved out.
- Length without comments and blank lines, so that deleting comments is not a fix.

## Measure

- Problems left in the touched functions, new and worse ones counted apart. Counted with `gocyclo`
  and an independent `go/ast` count, not with pejla or golangci-lint.
- Tests passing, size of the diff, tokens and time.
- Did the agent run the tool, and what did it do with the output?

## Second part: three bad files from Street Fighter III

CodeScene refactored this C code to a perfect score with CodeHealth, and both versions are public:
[before](https://github.com/codescene-research/3sx-baseline) (`17d47de7`) and
[after](https://github.com/codescene-research/3sx) (`8f26d682`). Can agents with only open source
checks, our skill and a playbook get as far?

- Files: `engine/hitcheck.c`, `engine/cmd_main.c` and `stage/bg.c`, with what is split out of them.
- One agent per file, one after the other, in one copy. The playbook starts empty and carries over.
- Checks: `lizard` for limits and duplication, a type check, and CodeScene's own script that
  compares all numbers, strings and calls with the original.
- Compared with their version: the same measurements, and a blind review.
- Not tested: that the game still plays the same. Their check needs the game's data file, which only
  comes with a legal copy. Instead, old and new functions run on the same random input
  (`poc/4/sf3/difftest`), and the reviewers read for changes in behaviour.
- Added after the first results: the same three files again, with nothing but the safety rules, and
  with only the linter. Two new blind reviewers per file compare the three versions.

Result, on branch `poc/4-agents` in `poc/4/sf3`:

| All three files | Before | CodeScene | Nothing | Linter only | Linter, skill, playbook |
|---|---|---|---|---|---|
| Functions over a limit | 44 | 0 | 41 | 0 | 0 |
| Highest complexity | 107 | 8 | 22 | 8 | 8 |
| Duplicated blocks | 48 | 26 | 15 | 15 | 0 |
| Behaviour differs from the original | - | yes, in `hitcheck.c` | no | no | no |
| Readable, average of 6 grades | - | - | 6.9 | 7.4 | 7.9 |
| Easy to change, average of 6 grades | - | - | 6.2 | 7.2 | 8.2 |

- All 6 reviewers put the full setup first. 5 of 6 put "nothing" last.
- Against CodeScene's version, 3 of 3 other blind reviewers preferred ours.
- CodeScene's `hitcheck.c` scores 10 and has a bug: commit `81f699e1` turned a `goto` out of two
  loops into a `return` out of one. Fixing only that removed all 593 differences. Their `cmd_main.c`
  showed none in a reviewer's own test. Their `bg.c` was only read.
- Not tested: a skill without a linter, so we can't say how much each part of the full setup did.

## Outcome

- B is as good as C: wrap existing linters, and write a rule only where none exists.
- C is better: find out which part did it, and keep that.
- A is as good as both: the lists don't help agents. Focus on the UI for people.
- The skill makes the difference, whatever the tool: ship the skill first.
- Unclear: decide if more runs are worth it. Ask first.

## You judge

Read the diffs without knowing the setup. Which code would you rather maintain? Is it better, or
just split into pointless helper functions?

## ADR

Own checks or a wrapper around linters. MCP or CLI is a later question.
