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
| Versions | What the Go version that pejla is built with can read, now 1.27 | 2.13 and 3 |
| Compared with | revive, as it is the one that counts. Not long conditions and copies | Scalafix's parser, with [our rule for it](../scalafix/README.md) |

How each thing is counted is in [counting rules](reference/counting-rules.md).

**When pejla can't read a file,** it says `NOT CHECKED` with the name, and the exit code is 2. The other files are still checked. So what is missing never looks healthy, but valid code that pejla can't read fails the job in CI too.

## Scala

Every pull request to pejla compares it with Scalafix on six public repos: bootzooka, cats, gitbucket, lila, scala3 and spark. The test fails if any function gets another name, line or value, except in the files in
[known.txt](../internal/scala/testdata/known.txt). On 2026-12-28 that was 121,334 functions in 9,304 files, and 22 files in the list. Folders called `tests` are left out, and so are spark's tests.

**Valid code that pejla can't read** (7 of the 9,304 files):

- **`.value` on a line of its own, indented less than the code it's for** but more than the `def`. In 3 files in lila. It works if it's indented as much as the `for`:

  ```scala
  class A:
    def f =
      for x <- g yield x
    .value
  ```
- **Some large classes** that start with `with X {` on a line of its own, and a `val` with a lambda as its value before one with an annotated type. In 4 files in cats. Smaller code of the same kind works.
- **Rare code that no file in these repos has:** `a &&[Int] b`, a parameter or value called `using`, `inline` as a name in `inline { a }`, `inline (3)` and `s"${ inline(3) }"`, and `a match { ... } && b`.
- **The experimental syntax for capture checking,** such as `uses`. Scalafix can't read that either.

**Code that pejla reads in another way than Scala does,** so that a value can be wrong. In 7 files, all in the scala3 repo. pejla can't tell when it happens:

- `||` or `&&` first on a line after an indented block or a `match` can be counted as a condition of its own.
- `else` after a line with only `()`, or a `while` with `()` on the next line at the same indentation, can give the wrong nesting.
- A line that starts with `{` and isn't indented more than the line before it belongs to that line, as in Scala 2. In Scala 3 it can be a statement of its own. No file in these repos has that.
- A comment before `def` on the same line, as in `/* a */ def f`, after a function without braces: the first function then goes on for too long.

**Broken code can be read as if it were valid.** We broke 500 files on purpose, and Scalafix rejected 418 of them. pejla accepted 8 of those. Your compiler finds that, so it only matters for code that doesn't compile.

**Not measured:** code directly in a class or object, and functions in a `val`. Generated files are measured, as Scala has no fixed text that says so.

**Taken care of,** as tree-sitter alone reads these wrong or not at all: `{` on a line of its own, and names such as `using`, `inline` and `extension` that Scala 3 has a use for too. pejla changes a copy of the code before tree-sitter reads it.

**Where Scalafix counts in another way:** it counts some blank lines in XML as code, and pejla none (7 files in spark). It also ends a function too early if `{` is on the line after `= self.withScope` (1 file).

We searched for upstream issues on 2026-12-28 and found none for these.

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

It must have a test that compares it with an established linter on public code, such as ruff for Python, a list of the files where they differ, and a section here that says what doesn't work.
