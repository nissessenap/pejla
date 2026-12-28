# Wrapping linters

**Question:** can pejla take all its numbers from existing linters, and still tell new, worse and old problems apart? (PoC 5)

## How we did it, Go

- We ran `golangci-lint` with `gocyclo`, `funlen`, `revive` and `dupl`, and compared with our own counter built on Go's parser, on hugo
  and prometheus.
- **To get every value:** linters report only what is over the limit, so we set each limit as low as it goes. Then we applied our own limits.
- **revive never says how deep the nesting is,** so we ran it again with limit 4, 5, 6 and so on until it was quiet.
- **The linters read a copy of the code,** not the repo. In the copy all files were one package, imports were gone and comments were blanked. In
  the repo itself, golangci-lint silently skipped files for other systems, and obeyed `//nolint`.
- **To notice when a linter is off,** we added a file with known numbers to every run. Wrong or missing numbers for it were an error.

That copying also removes `//nolint`. We now want people to use a linter's own way to accept a problem, so it can't be reused as it is. On 2026-12-23 we ran
golangci-lint 2.15.0 in a small repo with the lowest limit: a function with `//nolint:gocyclo` was gone from the output, and so was a `_windows.go` file.

## Result, Go: worked, except for nesting

| | `golangci-lint` wrapped | Our own counter |
|---|---|---|
| Complexity, arguments | Equal for all 18,559 functions | - |
| Nesting | Missed 878 of 1,067 deep functions: `range` loops didn't count | - |
| Length | A comment at the end of a line made a function shorter | Comments don't matter |
| Made-up worse nesting found | 3 of 20 | 20 of 20, in PoC 2 |
| Code needed | 466 lines | 348 lines |
| Review of one changed file in hugo | 4.9 s | 0.2 s |

- **Nesting has since been fixed** in [revive 1.18.0](https://github.com/mgechev/revive/releases/tag/v1.18.0). We tried it on one small file.
- The length problem goes away with `ignore-comments: false` in `funlen`, but then comments count as lines.

## revive run directly, 2026-12-23

golangci-lint hides problems with `//nolint`, so we tried [revive](https://github.com/mgechev/revive) 1.18.0 by itself, on the five Go repos. We gave it
the file names, and limits of 0 to get every value.

- **Fast:** 0.2 s or less for each whole repo. It needs no dependencies, and also reads files for other operating systems.
- **Complexity:** the same as gocyclo, except that revive counts `default`. That explained every one of the 1,156 differences in 31,343 functions.
- **Generated files** are left out, as we want. They were the only functions missing.
- **Nesting:** first it looked wrong, with 764 deep functions where our counter had 1,777. The definitions differ: revive starts again from 0 in a closure, and
  counts `else if` as one level deeper. With those rules, our count found the same 764 and one more.
- **A file that doesn't parse gives exit code 0.** pejla has to check for that itself, or a broken file passes.

Its numbers for arguments, length and cognitive complexity were not compared with anything.

## How we did it, Scala

We found no linter that handled nesting, so we wrote a rule of about 250 lines for [Scalafix](https://github.com/scalacenter/scalafix) 0.14.10. Copied
code came from CPD in PMD 7.30.0. Both ran as Java programs, with fixed versions from Maven Central.

- Scalafix's parser, Scalameta, reads the code. The project is not compiled.
- Each file is tried as Scala 3 first, then 2.13. The other way around, 2.13 accepts some Scala 3 code and gets it wrong.
- The rule writes its numbers to a file instead of reporting problems, so `scalafix:off` had no effect.

**How we checked it,** on the five Scala repos:

1. Against a second, separate Scalafix rule that is not public: complexity and length.
2. Against SonarSource's Scala analyser 1.17.0.146, the last one under an open licence. The two count differently, so we wrote down each
   difference as a rule, such as "a guard in a `for` counts", until every function agreed.
3. With changes made on purpose to real functions, some worse and some harmless.

## Result, Scala

- Complexity, nesting and arguments matched SonarSource's for all 40,113 functions, after 12 such differences. It found one bug in our rule.
- Complexity and length matched the other rule for 40,737 of 40,747 methods. The other 10 write `a.&&(b)`.
- 58 of 58 worse changes were found, and none of 51 harmless ones was reported.
- A review took 3-20 s. It needs Java 11 and 74 MB of downloads the first time.
- We changed three counting rules afterwards (`case _`, `for` loops, `override`). Every new difference had a known cause.

**The 12 differences,** where our rule and SonarSource's count differently:

| Complexity | Nesting | Arguments |
|---|---|---|
| A nested `def` counts on its own | The same | Extra constructors (`def this`) are methods |
| A `case` in a `catch` or a function counts | An `if` with `else` counts also when used as a value | `implicit` and `using` don't count |
| `case x`, which matches everything, doesn't | Two or more `case`s in a function are a level | |
| A guard in a `for` counts | A condition is not inside its own `if` or loop | |
| `a.&&(b)` counts like `a && b` | | |
| Extra constructors (`def this`) are methods | | |

The two totals differ as SonarSource has no entry for methods without a body.

**Hard cases:** a long, flat `match` counts as very complex though it is easy to read. In lila, 51 of 178 methods over the limit had about one line
for each `case`, before we changed the rules.

ast-grep can also check nesting in Scala, without Java. We found that later, and have not compared the two.

## The new Scala rule, 2026-12-27

The rule in [scalafix](../../scalafix/README.md) was written from scratch, without reading the old one. It reports through Scalafix, so `scalafix:off` works. We ran
both on the five Scala repos, on the same files, with all limits at 0. Scalafix compiled the new one from its source file:

- **Same functions:** all 42,722, with the same last line. 155 start later, as the new rule leaves out annotations.
- **Complexity and nesting:** equal for all of them.
- **Arguments:** equal for all 30,275 that are not an `override`. The new rule gives no value for those.
- **Length** has since changed to the body only, see below. When we compared, 148 of those 155 are shorter, as their annotations don't count. 22 others differ, all in lila. The old rule skipped blank lines in strings such as `s"""..."""`, but not in plain ones. The new one counts both.
- **Long conditions** are only in the new rule. 716 functions have 2 or more `&&` and `||` in one expression, and 264 have 3. Tested on small cases, and not compared with another tool.
- **Accepted problems:** the rule can also write a list of everything it found. On the five repos it had the same 201,163 values as Scalafix's
  output, as nobody there accepts anything. In one GitBucket file with a `scalafix:off` added, the four problems it hid were only in the list.
- **Gradle:** `gradle-scalafix` 0.3.1 with Gradle 9.9.3 ran the rule from its source file in a small project, with the same problems, and the same accepted ones, as the command line. It
  took 80 s the first time, with downloads. The command line ran on the same project without Gradle.
- **Line of the deepest nesting:** can differ. For a `match`, the new rule points at the word, and not at the start of what it looks at.

The first try differed more. It counted the guard of a `case`, and missed `x.match` in Scala 3, `case x @ _`, a function called `&&`, and an `if` inside the condition of
an `else if`. The rules were then changed to match the old one, so this shows that they agree, not that both are right.

**Length, changed the same day:** the numbers above count the whole `def`, as the old rule did. The rule now counts the body only, as in Go. 23,632 of the 42,722 functions
got shorter and none longer, and 503 have 70 lines or more, where it was 559. A script that counted lines in the text agreed for 5,463 of 5,467 simple functions. The other 4 have a
body such as `{ ... }.recover { ... }`, where the braces are not around the whole body and count.

## Also tried: parsing Go with tree-sitter

(PoC 1) We compared tree-sitter with gocyclo v0.6.0 and gocognit v1.3.0 on the five Go repos, 31,343 functions.

| | tree-sitter-go v0.25.0 | A maintained fork, v0.25.2 | Go's own parser, `go/ast` |
|---|---|---|---|
| Valid files rejected | 16, all in cli | 0 | 0 |
| Complexity equal | 100% on the other four | 100% | 100% |
| Time, five repos | - | 3.8 s | 0.3 s |
| Needs a C compiler | Yes | Yes | No |

- The official grammar lacks `new(expr)` (Go 1.26) and generic methods (Go 1.27). Its last commit is from September 2025
  ([#195](https://github.com/tree-sitter/tree-sitter-go/issues/195)).
- The fork rejects some other valid Go, and accepts some code that Go rejects.
- Tools built on tree-sitter can have the same gaps, such as repowise and qlty.
- `go/ast` is a library that comes with Go, not a linter. It follows new syntax by itself. Our cognitive count left out recursion, so it was
  1 lower for 163 functions.

## Scalafix from pejla, 2026-12-27

No longer how it works, see [our own Scala rules](#our-own-scala-rules-2026-12-28).

pejla gives Scalafix 0.14.10 copies of the files, our rule and our limits.

- **Scala 2 or 3?** Scalafix must be told, and reads a file wrong or not at all if it's the other one. We read three projects as both. Of 1,590 files that parsed both ways, one gave different values. As
  Scala 3, 13 files in cromwell failed that worked as Scala 2.13. As 2.13, 217 of the 278 files in gitbucket and 52 of 56 in bootzooka failed. So pejla reads everything as Scala 3, and what fails as 2.13.
- **Corrected 2026-12-28:** this said that one file in cromwell fails as both, because of `f(x: T)(y => z)`. We ran it again with the same versions: none of its 1,653 files does, and that code parses as both. The 13 that
  fail as Scala 3 have `{ x: A[B] => ... }` or `{ x: A.B => ... }`, without parentheses around `x` and its type.
- **Time:** 5 seconds for one file, and 16 for gitbucket.
- **Versions:** the rule compiles with 0.14.0 and 0.14.10. 0.13.0, 0.12.1 and 0.11.1 give an error, as their parser is older.

## Less to install, 2026-12-27

**Question:** what can pejla carry itself, so that developers have less to install? Throwaway code, on the [test repos](README.md#test-repos).

- **revive 1.18.0 as a library:** with limit 3 for nesting it gave as many problems as the program, 300 in cli and 487 in hugo. We only compared the number. The test
  program was 7.9 MB.
- **Copied code:** a check of 105 lines that compares words and signs, against jscpd 5.4.4. Both with at least 75 tokens and 10 lines, and only exact copies:

  | | Lines jscpd found | Of those, ours found | Lines ours found | Time, ours |
  |---|---|---|---|---|
  | cobra | 639 | 617 (97%) | 767 | 0.05 s |
  | gitbucket, Scala files | 1,181 | 1,124 (95%) | 1,139 | 0.2 s |
  | cli | 56,379 | 47,773 (85%) | 49,191 | 1.4 s |

  We didn't look into the differences. jscpd's `--similarity 0.8` also found 15 near copies in gitbucket's Scala files, which ours can't. jscpd's own program is 54 MB, and it
  reads a repo's `.jscpd.json` unless it gets another config.
  The real check has since been written, see [below](#our-check-for-copied-code-2026-12-27).
- **A Scala rule from a file:** Scalafix 0.14.10 with `--rules=file:Probe.scala` compiled and ran a tiny rule on one folder in gitbucket in 3 s.
- **Long conditions:** Go's parser and ast-grep 0.51.4 found the same 8 conditions in 16 files in cli. ast-grep reported syntax errors in all 16, though they are valid Go.
- **`else if` in revive:** of 764 functions with nesting 4 or more in the five Go repos, 87 are only that deep because of `else if`. `directive` in caddy gets 8, and would be 3.
- **Without a rule for nesting,** 99 of the 764 would get no warning for complexity (9) or length (80) either. golangci-lint's `nestif` only looks at `if`, and scores
  complexity and not depth.

## Our check for copied code, 2026-12-27

The check in `internal/copies`, written from scratch, against jscpd 5.4.4 with `--min-tokens 75 --min-lines 10 --mode weak`. Both got the same Go files: without generated ones, `vendor` and `testdata`. The commits were the
latest on that day, so newer than in [test repos](README.md#test-repos), except for cobra.

| | Lines jscpd found | Of those, ours found | Lines ours found | Pairs in jscpd | Problems in ours | Time, ours |
|---|---|---|---|---|---|---|
| cobra `7e347144575b` | 790 | 664 (84%) | 664 | 26 | 17 | 0.05 s |
| caddy `5d7ae8cad659` | 6,482 | 5,267 (81%) | 5,384 | 191 | 121 | 0.5 s |
| hugo `a6bbad429353` | 12,998 | 7,582 (58%) | 7,582 | 338 | 122 | 0.7 s |
| prometheus `af9983c9b63d` | 51,718 | 44,836 (87%) | 44,977 | 1,686 | 908 | 1.5 s |
| cli `0c8853fe5d5b` | 57,355 | 45,918 (80%) | 46,015 | 2,206 | 777 | 1.0 s |

- **Why jscpd finds more:** it splits strings into words, and hugo's tests have whole web pages in strings. In four others that we looked at by hand, it had also counted code at the ends that differs
  between the places, and what is equal was fewer than 75 tokens. It also counts the start of the next function, which gave us 2-5% more lines before we left that out.
- **Fewer problems than pairs,** as all places with the same code are one problem.
- **Words and signs:** compared with Go's own scanner on all 3,369 Go files in the five repos, also generated ones, 900 of 6.2 million tokens differ. Those are numbers such as `1e-3`, which
  are three tokens here, and signs without a space between them, such as `...*`, which are one.
- **Most copies are in tests.** 1,602 of the 1,945 problems have only test files.
- **Copies directly after each other** are the hard part. The first version missed two pairs in prometheus, though its tests passed. Now a test compares with a slow and simple search on random code.
- **In Scala:** comments start on the same line and have the same length as in Scalafix's parser, in all 4,500 files that it could read in cromwell, gitbucket, lila, otoroshi, bootzooka and cats.
  gitbucket has 30 problems and cats 47. We looked at the start and end of ten by hand, and all were real copies. We didn't compare with jscpd.
- **Where a Scala definition ends, 2026-12-28:** pejla works it out from brackets and indentation, for [its own comment](../format.md#accepted-problems-in-python-and-scala). It gave the same last line as Scalafix's parser for all 10,381
  functions in cromwell, gitbucket and bootzooka. It was adjusted on the same code: the first try was wrong for 17.
- **Known gaps, only seen in made-up code:** in code that repeats itself, a copy can be left out when it's next to a longer one in the same problem. After tables with more than 100 equal lines in
  several files, the same copy can be listed in more than one problem. When a short copy is a part of two different long ones, no problem names all its places.
- **Many files that are nearly the same are slow:** 800 made-up files with 5,000 tokens each, and one different word in each, took 25 s.
- **Memory:** up to 0.4 GB, for prometheus. Kubernetes, with 10,082 files, took 12 s and 2.4 GB, and a whole `pejla review --base` there 22-27 s. It was 1 s without copies.

## Our own Scala rules, 2026-12-28

pejla now counts in Scala by itself, from the tree of tree-sitter-scala 0.26.15, and doesn't use Scalafix. The code was written from scratch, and compared with our Scalafix rule on Scalafix 0.14.10. Everything had to be equal: names, types of the
arguments, lines, columns, all values, and the lines to look at. Two things don't count as different: Scalafix ends a function without braces after the comments below it, and leaves out a `)` at the end of a type.

| | Functions | Files that Scalafix can read | Differ | pejla can't read |
|---|---|---|---|---|
| bootzooka, cats, gitbucket, lila | 24,681 | 2,604 | 0 | 7 |
| scala3 | 37,964 | 2,995 | 7 | 0 |
| spark, without its tests | 58,689 | 3,705 | 8 | 0 |

- **In spark** it's Scalafix that we don't agree with: 7 of the 8 are blank lines in XML. Before we took care of `{` on a line of its own, and names such as `using`, 18 files differed or couldn't be read there.
- **Folders called `tests`** are left out in all of them.
- **The commits** are in `internal/scala/testdata/get-repos.sh`, and the files in `known.txt` next to it. What the gaps are is in [languages](../languages.md#scala).
- **Scalafix can't read** 160 files in scala3, of which pejla reads 156. Nobody checked the values in those.
- **An older version of cromwell and otoroshi** had no difference either, in 27,242 functions. They are not in the test in CI, to keep it short.
- **Time** for `pejla review --all`, with the check for copies: 0.3 s for bootzooka, 1.4 s for gitbucket, 6 s for lila. With Scalafix, one file took 5 s and gitbucket 16.
- **The program** is 13 MB.
