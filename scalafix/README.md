# Scalafix rule for Scala

Finds functions with a high complexity, deep nesting, many arguments, many lines or long conditions. How it counts is in
[counting rules](../docs/reference/counting-rules.md#scala). It only reads the code, so the project is not compiled.

```
A.scala:12:3: error: [Pejla.nesting] nesting 4, limit 4, lines 12-40, deepest at line 31: Server.start(String, Int)
```

The position is always where the function starts, after its annotations. The function has its argument types, also `implicit` and `using` ones. In Scala 3, what an
extension is for comes first: `extension (a: Int) def isBig` is `isBig(Int)`.

## Limits

In the Scalafix config. These are the defaults, and a value at the limit is a problem. With 0, every function is reported.

```
Pejla { complexity = 9, nesting = 4, arguments = 5, length = 70, conditional = 2 }
```

## Accept a problem

In [Scalafix's own way](https://scalacenter.github.io/scalafix/docs/users/suppression.html), for everything (`Pejla`) or one thing (`Pejla.complexity`):

- `// scalafix:ok Pejla.complexity` at the end of the function's first line, not counting annotations. The last line also works if it ends with `}`. In the middle of it, it does nothing.
- `// scalafix:off Pejla.complexity` above it and `// scalafix:on Pejla.complexity` below. Without `on`, it covers the rest of the file.
- `@SuppressWarnings(Array("scalafix:Pejla.complexity"))` on the function.

A reason goes after a semicolon: `// scalafix:off Pejla.complexity; the parser needs it`. Without the semicolon, Scalafix reads the reason as names of rules, and the comment does nothing.

`// scalafix:off Pejla.copy; reason` is for [copies](../docs/format.md#accepted-problems-in-scala), which pejla finds and not this rule. The rule only knows the name, so that Scalafix doesn't call the comment unused. It still does if something wider around it, such as `@SuppressWarnings(Array("scalafix:Pejla"))` or an earlier `scalafix:off`, hides the same. pejla ignores `@SuppressWarnings` for copies, so keep the comment then. Scalafix never says that the copy is gone.

Scalafix then says nothing about the problem. [The list](#the-list-for-pejla) still has its value.

## The list for pejla

With the environment variable `PEJLA_LIST` set to the absolute path of a file, the rule adds one line of JSON to it for each file it has read. It has every function, also healthy ones. This is one line, with breaks added:

```json
{"file": "/repo/A.scala", "functions": [
  {"name": "Server.start", "parameters": ["String", "Int"], "doc_line": 10, "first_line": 12, "column": 3, "last_line": 40,
   "values": {"complexity": 7, "nesting": 4, "length": 25, "conditional": 0, "arguments": 2}, "lines": {"nesting": 31},
   "suppressed": ["scalafix:Pejla.length"]}
], "comments": [{"line": 5, "column": 1, "text": " scalafix:off Pejla.nesting; the parser needs it"}]}
```

- `doc_line` is where the comments and annotations right above the function start.
- `suppressed` has what `@SuppressWarnings` says, on the function and on everything around it. `comments` has those that start with `scalafix:`.
- `lines` is where to look, for `nesting` and `conditional` that aren't 0.
- `parameters` also has `implicit` and `using` ones and what an extension is for. `arguments` doesn't count those, and an `override` has none, as its author can't change them.
- A file without functions has an empty list. One that can't be parsed is not there at all.
- `file` is the path as Scalafix has it, which can have a `/./` in it.

A value at the limit or over, that Scalafix printed nothing about for that file, line, column and rule, is accepted. The list doesn't say what the limits were, so give Scalafix your own with `--config`. Otherwise it uses those in the project's `.scalafix.conf`. Use a new file for each run, and not with `--diff` or `--diff-base`:
those also hide problems, and they would look accepted. pejla finds the reason in `comments`, and gives an error if nothing in the file accepts the problem.

## Test and try it

`sbt testFull`. Not `sbt test`, which can skip the tests when only the rule changed. The rule is one file, so that pejla can carry it and give it to Scalafix, which compiles it. Nothing is published. To try it on a folder, for Scala 3 with
`--scala-version 3`:

```
scalafix --rules file:src/main/scala/Pejla.scala --syntactic --scala-version 2.13 <folder>
```

pejla runs it with the limits in `internal/limits`. The tests for that are in `cmd/pejla/scala_test.go`, and use the small Gradle project in `sample`. They need `scalafix` on the `PATH`, and are skipped without it: `go test -v -run Scala ./cmd/pejla`.

It doesn't matter if the project is built with sbt, Gradle or something else, as nothing is compiled. In a Gradle project with the
[Scalafix plugin](https://github.com/cosmicsilence/gradle-scalafix) this also works, and runs the build:

```
./gradlew checkScalafix -Pscalafix.rules=file:/path/to/Pejla.scala
```
