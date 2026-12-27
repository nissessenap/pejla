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

Scalafix then says nothing about the problem. To see it anyway, set the environment variable `PEJLA_LIST` to the absolute path of a file. The rule adds every problem to it, one on each line,
as Scalafix prints them but without `error:`. What is only in the list is accepted. Use a new file for each run, and not with `--diff` or `--diff-base`: those also hide
problems, and they would look accepted. pejla still has to read the reason, and if the comment names what it accepts, from the code.

## Test and try it

`sbt testFull`. Not `sbt test`, which can skip the tests when only the rule changed. The rule is one file, so that pejla can carry it and give it to Scalafix, which compiles it. Nothing is published. To try it on a folder, for Scala 3 with
`--scala-version 3`:

```
scalafix --rules file:src/main/scala/Pejla.scala --syntactic --scala-version 2.13 <folder>
```

`sample/test.sh` does that on a small Gradle project, and compares with `sample/expected.txt`. It needs [`cs`](https://get-coursier.io/docs/cli-installation) and GNU diff.

It doesn't matter if the project is built with sbt, Gradle or something else, as nothing is compiled. In a Gradle project with the
[Scalafix plugin](https://github.com/cosmicsilence/gradle-scalafix) this also works, and runs the build:

```
./gradlew checkScalafix -Pscalafix.rules=file:/path/to/Pejla.scala
```
