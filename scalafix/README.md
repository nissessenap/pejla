# Scalafix rule for Scala

Finds functions with a high complexity, deep nesting, many arguments, many lines or long conditions. How it counts is in
[counting rules](../docs/reference/counting-rules.md#scala). It only reads the code, so the project is not compiled.

```
A.scala:12:3: error: [Pejla.nesting] nesting 4, limit 4, lines 12-40, deepest at line 31: Server.start(String, Int)
```

The position is always where the function starts. The function has its argument types, also `implicit` and `using` ones.

## Limits

In `.scalafix.conf`. These are the defaults, and a value at the limit is a problem. With 0, every function is reported.

```
rules = [Pejla]
Pejla { complexity = 9, nesting = 4, arguments = 5, length = 70, conditional = 2 }
```

## Accept a problem

In [Scalafix's own way](https://scalacenter.github.io/scalafix/docs/users/suppression.html), for everything (`Pejla`) or one thing (`Pejla.complexity`):

- `// scalafix:ok Pejla.complexity` at the end of the function's first or last line. In the middle of it, it does nothing.
- `// scalafix:off Pejla.complexity` above it and `// scalafix:on Pejla.complexity` below. Without `on`, it covers the rest of the file.
- `@SuppressWarnings(Array("scalafix:Pejla.complexity"))` on the function.

Scalafix then says nothing about the problem. To see it anyway, set `Pejla.list` to a file. The rule adds every problem to it, as the same lines that Scalafix prints, so what is
only in the list is accepted. Use a new file for each run. pejla still has to read the reason, and if the comment names what it accepts, from the code.

## Test and try it

`sbt test`. The rule is one file, so that pejla can carry it and give it to Scalafix, which compiles it. Nothing is published. To try it on a folder, for Scala 3 with
`--scala-version 3`:

```
scalafix --rules file:src/main/scala/Pejla.scala --syntactic --scala-version 2.13 <folder>
```
