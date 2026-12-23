# 0006: Use existing linters; build the CLI, storage and UI ourselves

- Status: proposed
- Date: 2026-12-23
- Replaces ADR 0001-0005, which are in the
  [git history](https://github.com/NissesSenap/pejla/tree/a944d6e/docs/adr)

## Context

We want the best possible code out of agents, in feature work and in large refactorings, and a way for
an organisation to see where to focus. That takes fixed rules that give the same answer every time, a
skill that says how to fix what they find, and a UI.

Linters exist for most of the rules. We don't want to maintain our own: every language has its own
syntax, and it keeps changing. No open source tool we looked at covers the rest.

## Decision

| Part | Choice |
|---|---|
| Rules for Go, Python, TypeScript | Existing linters, with our config and pinned versions |
| Rules for Scala | A small Scalafix rule of our own, as no linter covers it well. Scalameta does the parsing |
| Copied code | An existing tool, jscpd or PMD's CPD |
| CLI | Ours. Runs the linters, puts the results in one format, compares with the base, gives a score, finds hotspots in git history |
| Storage | Ours. CI on main sends metrics, never code, to a small API with Postgres |
| UI | Ours. From organisation to repo, file and function: hotspots, trends, what to fix first |
| Skill | Works from the CLI's list. Asks what a refactoring should achieve, and if public functions may change |

How it behaves:

- A review lists every problem in the functions a change touches, marked new, worse or existing.
- A file that can't be parsed, or a linter that fails, is an error and never a pass.
- Agents work from the list, and the target is zero. The score is an overview for people.
- Only a person can accept a problem. It stays visible.

Order: the CLI for Go and Scala together with the skill, then storage, then the UI, then Python and
TypeScript. Each step should be in real use before the next one is finished.

## Evidence

- [PoC 4](../poc/4-agent-value.md): agents did as well with existing linters as with our own checks. Limits
  and a skill both helped.
- [PoC 5](../poc/5-wrapper.md): our Scala rule agreed with SonarSource's analyser on 40,113 functions, once
  known differences in counting were explained. Wrapping failed for Go because nesting ignored `range` loops.
  [revive 1.18.0](https://github.com/mgechev/revive/releases/tag/v1.18.0) fixes that. We have only tried it on
  a small file, and golangci-lint did not include it on 2026-12-23.
- [PoC 3](../poc/3-hotspots-score.md): the score was no better than file size at finding files that later got fixes.

## Consequences

- The shared format is the hard part. Linters report different things, often only what is over a limit, and
  not always which function it is in. We need the function and the value to say "worse".
- Slower than measuring ourselves: 4.9 s against 0.2 s for one changed Go file in PoC 5.
- We depend on linters for new syntax and for bugs in how they count.

Revisit if the format needs so many special cases per linter that measuring ourselves is less work.

## Open

- What the shared format looks like. First thing to settle.
- Does a pull request fail from day one, or only warn?
- Limits, including for long files and cognitive complexity.
- How to score a whole repo.
- When change coupling and an MCP server come, if at all.

## Alternatives

- Our own rules for every language: full control, but the most to maintain.
- SonarQube Community: no pull request analysis, no hotspots from git history, Scala only through a plugin
  that is no longer maintained, and a licence that restricts use with AI.
- repowise or qlty as they are: good feedback for agents, but both passed files with syntax errors in our test,
  and the view of a whole organisation is paid.
- A plugin for Apache DevLake: its tables have nothing per function, and it takes no code quality data from CI.
