# Scalafix rule for Scala

Finds functions with a high complexity, deep nesting, many arguments or many lines. How it counts is in
[counting rules](../docs/reference/counting-rules.md#scala). It only reads the code, so the project is not compiled.

```
A.scala:12:3: error: [Pejla.nesting] nesting 4, limit 4, lines 12-40, deepest at line 31: Server.start(String, Int)
```

The position is always where the function starts. The function has its argument types, also `implicit` and `using` ones.

## Limits

In `.scalafix.conf`. These are the defaults, and a value at the limit is a problem. With 0, every function is reported.

```
rules = [Pejla]
Pejla { complexity = 9, nesting = 4, arguments = 5, length = 70 }
```

## Accept a problem

In [Scalafix's own way](https://scalacenter.github.io/scalafix/docs/users/suppression.html), for everything (`Pejla`) or one thing (`Pejla.complexity`):

- `// scalafix:ok Pejla.complexity` at the end of the function's first or last line. In the middle of it, it does nothing.
- `// scalafix:off Pejla.complexity` above it and `// scalafix:on Pejla.complexity` below. Without `on`, it covers the rest of the file.
- `@SuppressWarnings(Array("scalafix:Pejla.complexity"))` on the function.

Scalafix then says nothing about the problem, so pejla has to find accepted ones itself. That is not built.

## Test and try it

`sbt test`. The rule is not published. To try it, run `sbt package` and give the jar to the Scalafix command line, for Scala 3 with `--scala-version 3`:

```
scalafix --tool-classpath target/scala-2.13/pejla-scalafix_2.13-0.1.0-SNAPSHOT.jar --rules Pejla --syntactic --scala-version 2.13 src
```
