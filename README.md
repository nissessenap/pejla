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

The plan is one Go binary that runs where the code already is. So far, `pejla review` for Go, Python, Scala and TypeScript [works](#status), and there is a first version of [the server](docs/server.md):

- **CLI**: `pejla review` for a change or a whole repo, `pejla report` for the server
- **CI step** that shows the problems in the functions a PR touched. A setting decides if
  they fail the build
- **Optional server** (`pejla serve`, Postgres + web UI) for org-wide views,
  fed metrics by CI. It never receives source code. Coding agents can [ask it too](docs/server.md#asking-from-a-coding-agent),
  through MCP, but so far only when it runs on your own computer

No telemetry. No code or metrics leave your machine unless you send them to your
own server. Auto-update is planned: it will check for new releases, and can be turned off.

## Status

Pre-alpha. `pejla review` works for Go, with [revive](https://github.com/mgechev/revive) built in, and for Python, Scala and TypeScript, with our own rules. [What works in each language](docs/languages.md):

```sh
# Linux and Mac, from v0.2.0
sudo mkdir -p /usr/local/bin
curl -sSfL "https://github.com/NissesSenap/pejla/releases/latest/download/pejla_$(uname -s)_$(uname -m).tar.gz" |
  sudo tar -xz --no-same-owner -C /usr/local/bin pejla

pejla review --base origin/main  # problems in the functions you touched
pejla review --all               # problems in the whole repo
```

**[How to use pejla](docs/guide.md):** [install it](docs/guide.md#install), also on Windows or from source, read the output, accept a problem, run it in CI and with a coding agent, and what doesn't work yet.

See [docs/architecture.md](docs/architecture.md) for the plan and where to start, and
[docs/reference](docs/reference/README.md) for what we have tested and how. Planning to let
agents clean up a lot of old code? Read [this](docs/large-refactorings.md) first.

[skills/healthy-code](skills/healthy-code/SKILL.md) is a skill for coding agents. It works with
any check of code health, not only pejla.

## Licence

[Apache-2.0](LICENSE)
