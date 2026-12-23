# Wrapping linters

Can we take the numbers from existing linters, and still tell new, worse and old problems apart? Tested in
December 2026 on hugo and prometheus (Go) and five public Scala repos.

## Go: worked, except for nesting

| | `golangci-lint` wrapped | Our own counter |
|---|---|---|
| Complexity, arguments | Equal for all 18,559 functions, after rewriting the source first | - |
| Nesting | Missed 878 of 1,067 deep functions: `range` loops didn't count | - |
| Length | A comment at the end of a line made a function shorter | Comments don't matter |
| Code needed | 466 lines | 348 lines |
| Review of one changed file in hugo | 4.9 s | 0.2 s |

- Linters only report what is over the limit. We set every limit as low as possible to get all values, and applied our own after.
- **Nesting has since been fixed** in [revive 1.18.0](https://github.com/mgechev/revive/releases/tag/v1.18.0). We tried it
  on one small file. golangci-lint 2.16.0 still had the older version.
- The comment problem goes away with another `funlen` setting (`ignore-comments: false`).

## Scala: a small rule of our own, run by Scalafix

We found no linter that handles nesting, so we wrote a rule. Scalameta does the parsing.

- It agreed with SonarSource's analyser (the last LGPL version) on complexity, nesting and arguments for 40,113
  functions, after 12 differences in counting rules were explained.
- Complexity and length matched an independent rule for 40,737 of 40,747 methods.
- 58 of 58 changes made worse on purpose were found, and none of 51 harmless ones was reported.
- A review took 3-20 s. It needs Java and 74 MB of downloads.

Later we found that ast-grep can also check nesting in Scala. We have not compared the two.

**Hard cases in Scala:** a long, flat `match` counts as very complex though it is easy to read. Code outside
methods, such as `val route = ...`, is not measured.
