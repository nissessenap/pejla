# Linter output

**Since then:** pejla only uses revive, and [has its own rules](../architecture.md#decided) for other languages. The rest is kept as history, and for tests that compare with a linter.

What linters really print, as a start for the shared format. Run on small test files in
December 2026, with the configs in [linter setup](linter-setup/README.md). Shortened to the fields that matter.

## Go: `golangci-lint run --output.json.path stdout`

golangci-lint 2.15.0. One JSON object with a list `Issues`:

```json
{"FromLinter":"gocyclo","Text":"cyclomatic complexity 12 of func `Cyclo` is high (> 9)","Pos":{"Filename":"smells.go","Line":3,"Column":1}}
{"FromLinter":"gocognit","Text":"cognitive complexity 15 of func `NewSyntax` is high (> 14)","Pos":{"Filename":"new.go","Line":9,"Column":1}}
{"FromLinter":"funlen","Text":"Function 'Long' is too long (81 > 70)","Pos":{"Filename":"smells.go","Line":101,"Column":6}}
{"FromLinter":"revive","Text":"argument-limit: maximum number of arguments per function exceeded; max 4 but got 5","Pos":{"Filename":"new.go","Line":25,"Column":1}}
{"FromLinter":"revive","Text":"max-control-nesting: control flow nesting exceeds 3","Pos":{"Filename":"smells.go","Line":37,"Column":5}}
{"FromLinter":"revive","Text":"file-length-limit: file length is 1011 lines, which exceeds the limit of 1000","Pos":{"Filename":"longfile.go","Line":1012,"Column":0}}
{"FromLinter":"dupl","Text":"1-21 lines are duplicate of `dup2.go:1-21`","Pos":{"Filename":"dup1.go","Line":1,"Column":0},"LineRange":{"From":1,"To":21}}
```

| Rule | Value | Function | Line points at |
|---|---|---|---|
| gocyclo, gocognit | In the text | In the text | The function |
| funlen | In the text | In the text | The function's name |
| revive arguments | In the text | **Missing** | The function |
| revive nesting | **Missing**, only "exceeds 3" | **Missing** | The deep block, inside the function |
| revive file length | In the text | Not relevant | After the last line |
| dupl | Not relevant | **Missing** | Both places, one of them only in the text |

## Scala

Our Scalafix rule wrote its own file with one line for each function: file, start line and column, end line, name, the types around it, complexity, nesting, line
of the deepest nesting, arguments, lines of code, and argument types. Nothing is missing, but a rule that reports through Scalafix has to put this in a message.

Scalastyle prints text, without a function name:

```
error file=Smells.scala message=Cyclomatic complexity of 13 exceeds max of 9. line=6 column=6
```

## Python

ruff 0.17.8, `--output-format json`. The end is the end of the name, not of the function:

```json
{"code":"C901","message":"`cyclo` is too complex (12 > 9)","location":{"column":5,"row":1},"end_location":{"column":10,"row":1}}
{"code":"PLR1702","message":"Too many nested blocks (4 > 3)","location":{"column":5,"row":56},"end_location":{"column":27,"row":67}}
{"code":"PLR0913","message":"Too many parameters in function definition (5 > 4)","location":{"column":5,"row":71},"end_location":{"column":9,"row":71}}
```

pylint 4.2.1, `--output-format=json`, has the function in `obj`. complexipy 9.0.0, `--output-format json`, gives every function with its first and last line and its value
as a number:

```json
{"symbol":"too-many-arguments","message":"Too many arguments (5/4)","path":"smells.py","obj":"args","line":71,"endLine":71}
{"complexity":0,"function_name":"long","line_start":113,"line_end":194,"path":"smells.py"}
```

## TypeScript

eslint, `-f json`, with typescript-eslint and sonarjs:

```json
{"ruleId":"complexity","message":"Function 'cyclo' has a complexity of 12. Maximum allowed is 9.","line":1,"endLine":1}
{"ruleId":"max-depth","message":"Blocks are nested too deeply (4). Maximum allowed is 3.","line":23,"endLine":23}
{"ruleId":"max-params","message":"Function 'args' has too many parameters (5). Maximum allowed is 4.","line":31,"endLine":31}
{"ruleId":"max-lines-per-function","message":"Function 'long' has too many lines (83). Maximum allowed is 70.","line":65,"endLine":65}
```

## Copied code

jscpd 5.4.4, `--reporters json`, in the list `duplicates`. `kind` is `exact` here:

```json
{"format":"go","kind":"exact","lines":19,"tokens":97,"firstFile":{"name":"dup1.go","start":3,"end":21},"secondFile":{"name":"dup2.go","start":3,"end":21}}
```

CPD from PMD 7.30.0, `--format xml`. It can have more than two files in one entry:

```xml
<duplication lines="20" tokens="130">
  <file line="4" endline="23" column="11" endcolumn="2" path="Dup1.scala"/>
  <file line="4" endline="23" column="11" endcolumn="2" path="Dup2.scala"/>
</duplication>
```

## Any language

ast-grep 0.51.4, `--json=stream`. It **counts lines from 0**, unlike all others, and gives no value:

```json
{"ruleId":"scala-nesting-4","message":"nested 4 or more levels","file":"Smells.scala","range":{"start":{"line":45,"column":10},"end":{"line":49,"column":11}}}
```

lizard (`--csv`) gives every function with all values, also those under a limit. It is easy to read, but miscounts Scala and counts closures in Go apart.

SARIF is a standard format that golangci-lint, complexipy, biome, jscpd and ast-grep can write, according to their help. It has a place for file, line, rule and text,
but no common place for the value. We have not compared their output.

## Problems that someone accepted

Tested on 2026-12-23 with one accepted problem for each linter:

| Linter | How to see it |
|---|---|
| eslint | In `suppressedMessages` in the JSON output, with the reason |
| ruff | `--ignore-noqa` |
| pylint | `--enable=suppressed-message`. Gives the rule, but not the value |
| complexipy | `--no-ignore` |
| gocyclo, gocognit, revive, run directly | They don't read `//nolint`, so it is reported as usual. A `//revive:disable` does hide it |
| golangci-lint | We found no way |
| Scalafix | No flag found. Our own rule can report it |

We didn't look at jscpd, CPD or ast-grep.

## What this means for the format

1. **Finding the function** takes its first and last line, so that a line can be matched to it. Something must read the code for that. In Go
   that can be Go's own parser. In Scala our rule does it. In Python complexipy lists every function with its lines. TypeScript is open.
2. **Finding the value** means one pattern for each rule and linter version. Test each supported version on a file with known numbers, so that a
   changed text gives an error and not silence.
3. **"Over" is counted in two ways:** gocyclo with 9 reports from 10. In our tests, 9 was already a problem.
4. **revive has no function name, and no value for nesting.** The rest of its values are in the text.
