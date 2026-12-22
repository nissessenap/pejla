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

Limits in B are set as close to pejla's as the linters allow. In all three, one line in CLAUDE.md
says to run the tool and leave no problems in the code you touch. Same model, prompt and limits.
CLI only: no MCP, and the score is not a target ([ADR 0003](../adr/0003-hotspots-rank-score-does-not.md)).

## Tasks

One small public Go repo that has old problems, pinned before the first run:

1. **Feature:** an old commit that adds behaviour in or near a bad function. The agent gets a
   description, not the diff. The commit's tests are hidden and check the result.
2. **Refactor:** bring one bad package to zero problems. The existing tests must still pass.

2 tasks x 3 setups = 6 runs. No network, and no git history after the start commit.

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

## Outcome

- B is as good as C: wrap existing linters, and write a rule only where none exists.
- C is better: find out which part did it, and keep that.
- A is as good as both: the lists don't help agents. Focus on the UI for people.
- Unclear: decide if more runs are worth it. Ask first.

## You judge

Read all 6 diffs without knowing the setup. Which code would you rather maintain? Is it better, or
just split into pointless helper functions?

## ADR

Own checks or a wrapper around linters. MCP or CLI is a later question.
