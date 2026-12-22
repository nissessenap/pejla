# PoC 4: does pejla help agents?

**Question:** does an agent write better code with pejla, and is MCP better than just the CLI?

An MCP server is easy to build, so building one proves little. This tests whether we need it.

## Compare

| Setup | What the agent gets |
|---|---|
| A | Nothing |
| B | The CLI, and one line in CLAUDE.md: run `pejla review` before finishing |
| C | A minimal stdio MCP server with one tool, `review`, and the same line pointing at it |

Same model, prompt and limits in all three. Any other tools the agent has are identical.

## Tasks

10 old commits from the PoC 1 repos that add behaviour, come with tests, and touch
functions near a threshold. The agent starts at the parent commit and gets a description
of the behaviour, not the diff. The commit's tests are hidden and used to check the result.
No git history after the parent commit and no network, so the answer can't be looked up.

3 runs per task and setup: 90 runs. Runs from A, B and C are mixed, not run in blocks.

First do 2 tasks x 3 setups x 1 run. That checks the setup and gives a cost estimate.
**Ask before starting the full 90.**

## Measure

- Functions made worse, counted with gocyclo and gocognit, not with pejla.
- Hidden tests passing.
- Tokens and time.
- Did the agent run the review, and did it act on the findings?

## Pass

- C's `review` returns the same findings as the CLI for the same change.
- **pejla helps:** B or C has at least 30% fewer worsened functions than A, and passes
  at most 1 fewer of its 30 test runs.
- **MCP is worth it:** C has at least 20% fewer worsened functions than B, or the agent
  uses it in at least 20 percentage points more of the runs, with no more test failures.

## Outcome

- pejla doesn't help: improve the findings before building anything more for agents.
- It helps, MCP adds nothing: ship the CLI and a hook, postpone MCP.
- MCP is better: build it, and choose tools from what the agents used.

## You judge

Read 5 diffs from B or C. Is the code better, or just split into pointless helper functions?

## ADR

CLI or MCP for agents; the tool list if MCP.
