# Existing tools

Looked at on 2026-12-23, to see what we don't have to build. "Ran" means we tried it on one or two small public
repos. The rest comes from documentation and source code.

| Tool | Feedback to agents | Hotspots from git | Whole organisation | Main problem for us |
|---|---|---|---|---|
| SonarQube Community 26.12 (ran) | Weak | None | A list of projects | No pull requests, Scala dropped |
| repowise 0.65.0 (ran) | Good | Yes | Paid | Passes files with syntax errors |
| qlty 0.682.1 (ran) | Good, 1-2 s | Paid | Paid | Passes files with syntax errors |
| Apache DevLake 1.0 (not run) | None | Possible with own SQL | Yes, in Grafana | No code quality data except from SonarQube |
| CodeLore 0.30.0 (ran) | Yes | Yes | None found | Doesn't measure complexity in Go or Scala |

- **SonarQube Community:** its default rules found 0 problems in cobra, and a custom set found 37. Scala
  [needs a plugin](https://docs.sonarsource.com/sonarqube-community-build/analyzing-source-code/languages/scala)
  that Sonar no longer maintains. The [licence of the analysers](https://www.sonarsource.com/license/ssal/) restricts
  use with AI, and we have not asked Sonar what that means for agents.
- **repowise:** found a function we made bad on purpose in all four languages. Missed it when it was a Go 1.27 generic
  method. We found no way to change its limits.
- **qlty:** ends with exit code 0 also when it finds problems. Has no limit for function length, and missed Go
  arguments written as `a, b int`. Its licence seems to allow internal use.
- **DevLake:** collects delivery data such as deployments and pull requests. Its tables for code quality have no
  functions and no nesting, and its file metrics have no date. A plugin outside its repo must be built for the exact version.

## Linters by language

One small test file per problem, so this shows what a tool *can* find, not how often it is right.

| Problem | Go | Scala | Python | TypeScript |
|---|---|---|---|---|
| Complexity | gocyclo, gocognit | lizard, partly | ruff, complexipy | eslint, sonarjs |
| Function length | funlen, revive | lizard | ruff, counts statements | eslint |
| Arguments | revive | lizard, first list only | ruff | eslint |
| Nesting | revive 1.18.0 | ast-grep | ruff (preview) | eslint |
| File length | revive | scalastyle, 2.13 | pylint | eslint |
| Copied code | jscpd, CPD, dupl | jscpd, CPD | jscpd, CPD | jscpd, CPD |
| Files that mix subjects | none | none | weak | none |

- ast-grep needs a rule written by us, in config. Near copies were found by jscpd, tested for Go only.
- golangci-lint only looks at changed lines by default. With `--whole-files` it lists everything in the
  changed files, but doesn't say what got worse.

## CodeScene's skills

Read at commit `334510d` of [codehealth-mcp](https://github.com/codescene-oss/codehealth-mcp). Theirs cover which
files to fix first, what to test first and who owns the code; several need a paid plan. Ours covers what they don't
mention: the goal of a refactoring, breaking changes, and adding tests first.
