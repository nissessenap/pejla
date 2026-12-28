# Linter setup

Configs from a test on 2026-12-23. They are not what pejla ships: it only uses revive, and [has its own rules](../../architecture.md#decided) for other languages.

**How it was done:** one small file for each language with one example of each problem, then every linter on it, in containers. We
noted hit or miss. The table shows the tools that hit. The test files are not saved here. Nearly one example for each problem, so this shows what a tool *can* find, not how often it is right.

| File | For | Run with |
|---|---|---|
| [golangci.yml](golangci.yml) | Go | `golangci-lint run -c golangci.yml` |
| [ast-grep.yml](ast-grep.yml) | Go, Scala, Python: nesting, long conditions, bumpy road | `ast-grep scan -r ast-grep.yml .` |
| [pyproject.toml](pyproject.toml) | Python: ruff 0.17.8 and pylint 4.2.1. Add complexipy for cognitive complexity | `ruff check .` |
| [eslint.config.mjs](eslint.config.mjs) | TypeScript: eslint, typescript-eslint, sonarjs. Crashed with TypeScript 7.1.2 | `eslint .` |

Copied code, all languages: `jscpd --min-lines 5 --min-tokens 50 --similarity 0.8 .` (jscpd 5.4.4).

| Problem | Go | Scala | Python | TypeScript |
|---|---|---|---|---|
| Complexity | gocyclo, gocognit | lizard, partly in Scala 3 | ruff, complexipy | eslint, sonarjs |
| Function length | funlen, revive | lizard | ruff, counts statements | eslint |
| Arguments | revive | lizard, first list only | ruff | eslint |
| Nesting | revive 1.18.0, ast-grep | ast-grep | ruff (preview) | eslint |
| Long conditions | ast-grep | ast-grep | ruff (preview) | sonarjs |
| Bumpy road: several nested blocks in one function | ast-grep | ast-grep | ast-grep | eslint |
| File length | revive | Scalastyle | pylint | eslint |
| Exact copies | jscpd, CPD, dupl | jscpd, CPD | jscpd, CPD, pylint | jscpd, CPD |
| Near copies | jscpd | not tested | not tested | not tested |
| Files that mix subjects | none | method count only | weak | none |

## Watch out

- **jscpd and ast-grep are no longer planned,** see [less to install](../wrapping-linters.md#less-to-install-2026-12-27).
- **revive is now built into pejla,** and not run through golangci-lint, see [less to install](../wrapping-linters.md#less-to-install-2026-12-27). golangci.yml is kept for its revive settings.
- **Nesting in Go:** golangci-lint 2.16.0 has revive 1.17.1, which ignores `range` loops. revive 1.18.0 counts them.
- **The limits are as we tested them,** and not CodeScene's everywhere. gocyclo with 9 reports from 10: use 8 to make 9 a problem.
- **Bumpy road** in Go gave 626 hits in hugo's 966 files. Too many to use as a limit without tuning.
- **Only changed lines:** golangci-lint's `--new-from-rev` misses an old function that got worse if its first line didn't change. With
  `--whole-files` it lists everything in the changed files, but not what got worse.
- **lizard and Scala:** a Scala 3 `match` without braces scored 2 instead of about 12.
- **Scalastyle** is no longer developed, and fails on Scala 3 definitions outside a class.
- **PMD's own rules** (not CPD) crashed on every Scala file with a `for`.
