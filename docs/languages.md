# What works in each language

Built today: Go and Scala. Files in other languages are not looked at, and nothing says so.

| | Go | Scala |
|---|---|---|
| Files | `.go` | `.scala`, so not `.sbt` or `.sc` |
| Complexity, nesting, arguments, function length | Yes | Yes |
| Long conditions | Yes | Yes, inside a `def` |
| Copied code | Yes | Yes |
| Cognitive complexity | Measured, without a limit | No |
| Length of a file | Yes | No |
| Read with | Go's own parser | [tree-sitter-scala](https://github.com/tree-sitter/tree-sitter-scala), built into pejla |
| Counted by | [revive](https://github.com/mgechev/revive), and pejla for the rest | pejla |
| [Versions](#versions) with a test. [Which ones we support](architecture.md#which-versions-of-a-language) | 1.26 and 1.27 | 2.13, 3.3 LTS, 3.9 LTS and 3.10 |
| Compared with | revive, as it is the one that counts. Not long conditions and copies | Scalafix's parser, with [our rule for it](../scalafix/README.md) |

How each thing is counted is in [counting rules](reference/counting-rules.md).

**When pejla can't read a file,** it says `NOT CHECKED` with the name, and the exit code is 2. The other files are still checked. So what is missing never looks healthy, but valid code that pejla can't read fails the job in CI too, unless you [leave out the file](guide.md#leave-out-files).

## Versions

**Each version in the table has a file with the syntax that was new in it,** in [testdata/versions](../cmd/pejla/testdata/versions). On every pull request:

- pejla reviews the files, and must give the right values for every function in them.
- The language's own compiler must accept each file, and an older one must not. So we know that the code is right, and really new.
- Code that pejla can't read is in the folders called `unreadable`, and must give `NOT CHECKED`.

This shows that pejla reads what we thought of. How it does on real code is what the comparison with another linter is for.
Only what is final in a version is tested, not what it calls preview or experimental.

**Every Monday, [a job](../.github/workflows/language-versions.yml) compares these files with what each project maintains,** according to [endoflife.date](https://endoflife.date). It opens an issue if a version is new or no longer maintained.

**To add a version or a language:** add `<language>/<version>.<suffix>`, and write above each function what pejla should say. [versions_test.go](../cmd/pejla/versions_test.go) finds the file by itself. For a new language, also check the files with its compiler, as `compile-scala.sh` does. If endoflife.date doesn't have the language, say in `compare-maintained.sh` where to look instead. To drop a version, delete its file.

## Scala

Every pull request to pejla compares it with Scalafix on six public repos: bootzooka, cats, gitbucket, lila, scala3 and spark. The test fails if any function gets another name, line or value, except in the files in
[known.txt](../internal/scala/testdata/known.txt). On 2026-12-28 that was 121,334 functions in 9,304 files, and 22 files in the list. Folders called `tests` are left out, and so are spark's tests.

**[Issue 48](https://github.com/nissessenap/pejla/issues/48) has every gap in the parser,** with examples, and the files where we saw them.

**Valid code that pejla can't read** (7 of the 9,304 files). Where no files are named, none of these repos has it:

| | Scala 2.13 | Scala 3 |
|---|---|---|
| Some long bodies of `new B { ... }`. In 4 files in cats | Yes | Yes |
| A line that starts with `.`, such as `.value`, and is indented less than the code above it, in a body without braces. In 3 files in lila | Yes | Yes |
| `a &&[Int] b` | Yes | Yes |
| `using` as a name first in parentheses, as in `def f(using: Int)` or `g(using)` | Yes | Not valid |
| `inline` as a name in `inline { a }`, `inline (3)` and `s"${ inline(3) }"` | Yes | Not valid |
| `opaque into type A = B`. `into opaque type` works | Not valid | Yes, from 3.9 |
| `\|\|` or `&&` first on the line after a `match` | Not in practice | Yes |
| Some of the experimental syntax for capture checking, such as `uses` after the parameters. In 1 file in scala3, which Scalafix can't read either | Not valid | Yes |

**Code that pejla reads in another way than Scala does,** so that a value can be wrong. In 7 files, all in the scala3 repo. pejla can't tell when it happens:

| | Scala 2.13 | Scala 3 |
|---|---|---|
| A comment before a definition on the same line, as in `/* a */ def f`, after a function whose body is on the lines below, without braces: the first function then goes on for too long | Yes | Yes |
| `if`, `else`, `for` or `while` with its body on the next line, without braces and not indented: what comes after it is counted as if it were inside | Yes | Yes |
| `\|\|` or `&&` first on the line after a block that starts with `:`, or after code with a `match`: can be counted as a condition of its own | Not in practice | Yes |
| `else` after a line with only `()`: can give the wrong nesting | Not seen | Yes |
| A `{` first on a line that isn't indented more than the line before: always belongs to that line, as in Scala 2, but can be a statement of its own. No file in these repos has that | No | Yes |

**Broken code can be read as if it were valid.** We broke 500 files on purpose, and Scalafix rejected 418 of them. pejla accepted 8 of those. Your compiler finds that, so it only matters for code that doesn't compile.

**Not measured:** code directly in a class or object, and functions in a `val`. Generated files are measured, as Scala has no fixed text that says so.

**Taken care of,** as tree-sitter alone reads these wrong or not at all: `{` on a line of its own, and names such as `using`, `inline` and `extension` that Scala 3 has a use for too. pejla changes a copy of the code before tree-sitter reads it.

**Where Scalafix counts in another way:** it counts some blank lines in XML as code, and pejla none (7 files in spark). It also ends a function too early if `{` is on the line after `= self.withScope` (1 file).

We searched for upstream issues on 2026-12-28 and found none for these. Nothing is reported yet.

## Go

Nothing in the language is missing, as Go's own parser reads the code. [Known gaps](format.md#where-it-comes-from) are about which functions and files are measured.

## Not built yet: Python and TypeScript

**Which parser they get is open.** What tree-sitter can't read there today, from our tests on 2026-12-28:

| | Missing | Upstream issue |
|---|---|---|
| Python | `lazy import` (3.15) | [#335](https://github.com/tree-sitter/tree-sitter-python/issues/335) |
| Python | `*` and `**` in comprehensions (3.15) | [#352](https://github.com/tree-sitter/tree-sitter-python/issues/352) |
| Python | Defaults for type parameters, `def f[T = int]` (3.13) | [#346](https://github.com/tree-sitter/tree-sitter-python/issues/346) |

## Adding a language

It must have:

- a test that compares it with an established linter on public code, such as ruff for Python, and a list of the files where they differ
- a test for the syntax in [each supported version](architecture.md#which-versions-of-a-language)
- a section here that says what doesn't work
