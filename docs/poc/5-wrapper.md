# PoC 5: one list from existing linters, for Go and Scala

**Question:** can pejla take its numbers from existing linters, in two languages, and still tell new,
worse and old problems apart? [ADR 0004](../adr/0004-wrap-existing-linters.md) says to wrap linters;
this tests if it works.

## Tools

| | Go | Scala |
|---|---|---|
| Complexity, length, arguments | `golangci-lint`: `gocyclo`, `funlen`, `revive` argument-limit | [Scalafix](https://github.com/scalacenter/scalafix) 0.14.10 with a small rule of our own |
| Nesting | `revive` max-control-nesting: only says that it is over the limit | The same rule |
| Duplicated code | `dupl` in `golangci-lint` | CPD from [PMD](https://github.com/pmd/pmd) 7.30.0 |

Linters report only what is over their limit. We set the limits to the minimum, so that they report
every function, and apply our own limits after.

Looked at and not used for Scala: Scalastyle (last push 2022, no nesting), SonarSource's analyser (its
licence forbids competing products), Scapegoat and WartRemover (bug patterns, and they must compile the
project). lizard is not used at all: on hugo it missed 18% of the Go functions over the complexity limit.

## Build

- `pejla problems` and `pejla review --base <ref>` with the same output as before, for both languages.
- Our own linter config, never the repo's: a repo must not be able to turn a check off.
- The Scala rule parses only; the project is not compiled. It counts 1, plus one for each `if`, `while`,
  `do`, `case`, `for` guard, `&&` and `||`. Nested `def`s count on their own. Tests are checked, as in Go.
- Generated files are skipped and counted. Every other file that a linter did not look at is listed.

## Pass

| # | Check |
|---|---|
| 1 | Go, hugo and prometheus: complexity and arguments equal our own `go/ast` count for 100% of the functions in the files that were checked |
| 2 | Every file in git is checked, generated or listed as skipped. None is missing |
| 3 | Go, the commits of [PoC 2](2-review.md): same new, worse and old verdicts for complexity and arguments. Every difference has a cause |
| 4 | Scala, the repos below: complexity and length equal an independent Scalafix rule for at least 99% of the `def`s; every mismatch has a cause |
| 5 | Scala nesting and arguments: handwritten test files, with typical API code: HTTP routes, `Future` chains. All made up |
| 6 | Both languages: at least 20 made-up worse changes, all found; at least 10 harmless ones, none reported. A copied block is found as new |
| 7 | A file that does not parse, or a linter that is missing or crashes, is an error |
| 8 | Review of a one-file change takes under 10 s for hugo and under 30 s for the largest Scala repo |

| Scala repo | Commit | Scala |
|---|---|---|
| gitbucket/gitbucket (QUICK) | `4053d8eb0b77d662ce40516fd820f7c161ed018f` | 2.13 |
| broadinstitute/cromwell | `a7bc23e0b7aed2313cff03f667b0c96e64feeec9` | 2.13 |
| softwaremill/bootzooka | `aa41c603918d8d195a75f1e8684c26e2f19c335b` | 3 |
| MAIF/otoroshi | `c02f8f14be5c30069843af8f80ddb837f2e33103` | 3 |
| lichess-org/lila | `f0a3c843cda1cc5966f8b6a604182aae73ebfce3` | 3 |

## Kill

Wrong numbers, or files that disappear without a word, that we can't fix from outside the linter. Then
we keep our own measuring for that language, and use linters only for what we don't measure.

## You judge

The list for one Go and one Scala repo: is it what you would want an agent to work from? For Scala, are
simple `match` arms counted too hard?

## ADR

Whether [ADR 0001](../adr/0001-parse-go-with-go-ast.md) still stands: our own Go numbers, or the linter's.
