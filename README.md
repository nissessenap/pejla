# pejla

> *pejla läget* (Swedish): to take a sounding; to check how things stand.

pejla measures how healthy your code is and where it hurts: per-function code
smells, a 1–10 score, and hotspots from git history.

## Goal

Get the best possible code out of agents, in feature work and in large refactorings:
healthy code that both people and agents can work in. Fixed rules decide what is
unhealthy, whatever the size of the latest change. A skill guides how to fix it, with a
clear list and a target. A UI shows an organisation where to focus.

Every new feature should serve that. The idea comes from CodeScene's work on code
health. Their results are for their own metric; pejla has to prove its own.

- [How Code Health Determines AI Performance](https://codescene.com/hubfs/whitepapers/AI-Ready-Code-How-Code-Health-Determines-AI-Performance.pdf) (whitepaper, PDF): agents introduce more defects in unhealthy code
- [Refactoring at Scale with Agents](https://codescene.com/blog/case-study-refactoring-at-scale-with-agents): 300k lines brought to a perfect score, with the metric as feedback
- [Practices I Abandoned with Agents](https://adamtornhill.substack.com/p/practices-i-abandoned-with-agents): larger steps, still driven by a failing test
- [The Cost of Faster Coding](https://adamtornhill.substack.com/p/compressed-cognition-the-hidden-cost): automate checks, because people can't review every detail
- [CodeHealth MCP](https://codescene.com/product/code-health-mcp): the closest existing product

One Go binary that runs where the code already is:

- **CLI**: `pejla review` for a change, `pejla report` for the server
- **MCP server** over stdio for coding agents, after the CLI
- **CI step** that shows the problems in the functions a PR touched. A setting decides if
  they fail the build
- **Optional server** (`pejla serve`, Postgres + web UI) for org-wide views,
  fed metrics by CI. It never receives source code.

No telemetry. No code or metrics leave your machine unless you send them to your
own server. Auto-update checks for new releases and can be turned off.

## Status

Pre-alpha. `pejla review` works for Go, and needs [revive](https://github.com/mgechev/revive):

```sh
go install github.com/mgechev/revive@v1.18.0
go install github.com/NissesSenap/pejla/cmd/pejla@main

pejla review --base origin/main             # problems in the functions you touched
pejla review --base origin/main --accepted  # also those with //nolint
pejla review --base origin/main --fail      # exit with 1 if there are any, for CI
pejla review --base origin/main --json      # the format in docs/format.md
```

A linter that is missing or fails, or a file that doesn't parse, always gives exit code 2.
Copied code and long conditions are not checked yet. See
[docs/architecture.md](docs/architecture.md) for the plan and where to start, and
[docs/reference](docs/reference/README.md) for what we have tested and how. Planning to let
agents clean up a lot of old code? Read [this](docs/large-refactorings.md) first.

[skills/healthy-code](skills/healthy-code/SKILL.md) is a skill for coding agents. It works with
any check of code health, not only pejla.

## Licence

[Apache-2.0](LICENSE)
