# 0001: Parse Go with go/ast, other languages with tree-sitter

- Status: accepted
- Date: 2026-12-22

## Context

The plan was tree-sitter for every language, so that smell rules are written once.
PoC 1 tested that for Go. The official Go grammar rejects valid files in cli/cli, which hit
the kill rule, so we also tried a maintained fork and Go's own parser. The fork passes
criteria 1-7 on the pinned repos, but rejects valid Go elsewhere, so the kill rule still holds.

## Decision

We will parse Go with `go/parser` and `go/ast`, and use tree-sitter for languages without a
parser in Go's standard library. All languages give the same output and follow the counting
rules below.

Go counting rules:

- Functions listed, cyclomatic and cognitive: as gocyclo v0.6.0 and gocognit v1.3.0.
- Function literals directly in a package-level `var` are listed. gocognit has no number for
  them; we score the body like any function.
- Nesting: the body is 0. `if`, `for`, `switch`, `select` and a closure add 1; `else if` and
  `case` add nothing.
- Arguments: `a, b int` is 2, the receiver is not counted. Length includes the signature.
- Open: recursion in cognitive complexity, left out of the PoC code after `e78a355`. It takes 183 of 699 analyzer lines and a
  package-wide pass, and changes 163 of 31,343 functions by 1. PoC 2 can show if it matters.

## Evidence

At commit `e78a355`: `make poc-1`, which also compares every field with go/ast, on the five pinned repos
(31,343 functions).

| | Official grammar v0.25.0 | Fork v0.25.2 | go/ast |
|---|---|---|---|
| Valid files rejected in the pinned repos | 16, all in cli | 0 | 0 |
| Cyclomatic, cognitive equal | 100% on the other four | 100% | same as the fork |
| Time, five repos | - | 3.8 s | 0.3 s |
| Needs cgo and a C compiler | yes | yes | no |

- The go/ast version leaves out recursion, so its time is slightly flattering. Its cognitive
  value was equal to pejla's, or 1 lower.
- The two also agree on all 76,529 functions in Go 1.27's own source, for every field.
- The official grammar lacks `new(expr)` (Go 1.26) and generic methods (Go 1.27), and its last
  commit is from September 2025
  ([#195](https://github.com/tree-sitter/tree-sitter-go/issues/195)).
- The fork, [stefanvanburen/tree-sitter-go](https://github.com/stefanvanburen/tree-sitter-go),
  still rejects some valid Go, such as a const group that ends in `/* comment */)`. That hit
  2 files outside Go's own compiler tests in about 44,000 from the local module cache: u-root's
  `cmds/exp/ectool/commands.go` and `algorithms.go` in lestrrat-go/dsig.
- The fork also accepts code that Go rejects, such as a missing trailing comma, so a broken
  file can pass as fine. Both lists are tests in `internal/analyze/syntax_test.go`.
- Both grammars read a parameter group of ten or more names wrongly without reporting an error.

## Consequences

- New Go syntax works when we build with the new Go version. No grammar to follow or fork.
- The counting walk exists once for Go and once for tree-sitter languages, 100-130 lines each.
  The same test cases must run against both.
- cgo is only needed once a tree-sitter language is added.
- Any tree-sitter grammar gets compared with a real parser on a large corpus before we trust
  it: a tree without errors can still be wrong. PoC 5 does this for Scala.
- One file that fails to parse gives no result for the whole repo. PoC 2 must decide whether
  that is right for a review, or if we need partial output that still exits non-zero.

Revisit if keeping two walks in step costs more than following a grammar.

## Alternatives

- Official tree-sitter-go: rejects current Go.
- The fork: right numbers, but it rejects some valid Go and accepts some invalid Go, and one
  small project decides when we support new syntax.
- Send the missing syntax to the fork as PRs: possible, but the official grammar is not taking
  such fixes, and we would still depend on the fork.
- tree-sitter for Go with go/ast as a fallback: two parsers for one language.
