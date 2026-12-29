# The format

**Built for Go, Python, Scala and TypeScript.** The rest is planned. What revive and our own rules find is turned into this. The CLI, the server and the UI know only this format, and not where it comes from.

It has the linters and parsers that were used, [the limits that the repo has changed](#rules), the functions with their values, the problems, and the files that were skipped. This is what `pejla report` sends,
together with the commit, and [how often each file changed, who changed it, and which files change together](server.md#what-the-cli-sends-and-when).

```json
{
  "format": 7,
  "linters": [{"name": "revive", "version": "1.18.0"}, {"name": "pejla", "version": "0.1.0"}],
  "limits": [{"rule": "length", "language": "Go", "value": 100, "default": 80}],
  "functions": [
    {
      "file": "server.go", "name": "(*Server).Start", "parameters": ["context.Context", "string"],
      "first_line": 10, "column": 1, "last_line": 95,
      "values": {"complexity": 23, "cognitive": 31, "nesting": 4, "arguments": 2, "length": 84, "conditional": 0},
      "commits": 7
    }
  ],
  "problems": [],
  "skipped": [{"file": "api.pb.go", "reason": "generated"}]
}
```

## Problems

**In a function.** `line` is where to look, for `nesting` and `conditional`. If some of the places in the function are accepted, it's the worst of the others,
while `value` is still the highest of all:

```json
{
  "rule": "nesting", "value": 4, "limit": 4, "linter": "revive",
  "places": [{"file": "server.go", "function": "(*Server).Start", "first_line": 10, "column": 1, "last_line": 95, "line": 61}]
}
```

**Accepted,** with the reason from the comment, or an empty one if there is none:

```json
{
  "rule": "complexity", "value": 23, "limit": 9, "linter": "revive",
  "places": [{
    "file": "server.go", "function": "(*Server).Start", "first_line": 10, "column": 1, "last_line": 95,
    "accepted": {"reason": "flat list of cases, easy to read", "general": false}
  }]
}
```

**In a file.** No function:

```json
{
  "rule": "file-length", "value": 1240, "limit": 1000, "linter": "revive",
  "places": [{"file": "server.go", "first_line": 1, "column": 1, "last_line": 1240}]
}
```

**Copied code.** Two or more places. The value is the number of lines, and of the longest place if they differ. This one is not accepted, as only one of the places is:

```json
{
  "rule": "copy", "value": 19, "limit": 10, "linter": "pejla",
  "places": [
    {"file": "a.go", "first_line": 3, "column": 9, "last_line": 21, "accepted": {"reason": "generated twin", "general": false}},
    {"file": "b.go", "first_line": 40, "column": 9, "last_line": 58}
  ]
}
```

**Similar functions.** Two or more places, and each is a whole function. The value is how similar the two most similar ones are, in percent:

```json
{
  "rule": "similar", "value": 86, "limit": 75, "linter": "pejla",
  "places": [
    {"file": "a.go", "function": "shipping", "first_line": 3, "column": 1, "last_line": 21},
    {"file": "b.go", "function": "returning", "first_line": 40, "column": 1, "last_line": 57}
  ]
}
```

## Rule names

They say what is measured. CodeScene names the problem instead:

| Ours | Problem from | What it is | CodeScene |
|---|---|---|---|
| `complexity` | 9 | Number of ways through a function: `if`, `for`, `case`, `&&` and so on | Complex Method |
| `cognitive` | Not set | The same, but nested code counts more | None |
| `nesting` | 4 | How deep blocks sit inside each other | Nested Complexity |
| `arguments` | 5 | Arguments of a function | The same thing. We haven't checked their exact name |
| `length` | 80 | Lines in a function's body, in Go also comments and blank ones | Large Method |
| `conditional` | 3 | Most `&&` and `\|\|` in one expression | Complex Conditional |
| `file-length` | 1000 | Lines in a file | Lines of Code in a File |
| `copy` | 10 | Lines of copied code, from about 75 tokens (words and signs) | Code Duplication. Theirs also looks at which copies are changed together |
| `similar` | 75 | How similar functions of at least 10 lines are, in percent | The same as `copy` |

These are limits for Go. The others are in [counting rules](reference/counting-rules.md#limits), and a repo can [change them](guide.md#change-the-limits). `limit` in a problem is the one that was used. Numbers can differ from CodeScene's, as the counting does.

**Not covered:** Brain Method (long, complex and deeply nested at once) can be worked out from the values. Bumpy Road gave too many hits in our test.
Low Cohesion, functions in the same file that have nothing to do with each other, has no good open source tool that we found.

## Rules

- **A report lists all functions,** also healthy ones. Hotspots, the score and a later comparison with main need their values. [A review](#what-a-review-shows) of a change only lists those that
  were touched, so it must not be sent to the server.
- **`commits`** is how many commits on main touched the function in the last 12 months. Only [`pejla report`](server.md#what-the-cli-sends-and-when) counts them, and it leaves out a 0.
- **0 means measured, and none.** revive says nothing about a 0, so pejla fills it in when revive covers the function. A value that nothing measured is left out.
- **`limits`** has the limits that the repo [has changed](guide.md#change-the-limits), with pejla's own as `default`, and is empty if there are none. There is one for each language that the repo has files in, as `Go`, `Python`, `Scala` or `TypeScript`, if its default is another. `copy` and `similar` have no `language`, as they are the same for all.
- **Accepted problems are always included.** The CLI and the UI choose if they are shown.
- **One problem for each rule and function,** with the highest value, also when several blocks or conditions in it are at the limit or over. For copied code and similar functions, each group is a problem of its own.
- **A problem is accepted when all its places are.** For copied code and similar functions, that means every one of them. For several blocks or conditions in one function, all that are at the limit or over.
- **`general`** means that the comment didn't name what it accepts, such as `//nolint`. It still counts as accepted, but may be about something else, so
  the CLI and the UI show how many there are.
- **A value at the limit is a problem.** So limits are written as the first bad value: arguments 5, not "at most 4".
- **Lines and columns start at 1,** and `last_line` is included. Paths are from the root of the repo, with `/`.
- **A place points to its function** with file, first line and column. Two functions can start on the same line. A function starts after its decorators or annotations,
  and where the function itself does: not at the variable it's kept in, and not at a `=>` further in.
- **In a review of a change, a place in `similar` can point to a function that isn't in `functions`,** as the change didn't touch it.
- **A problem outside every function** has a place without `function`, for any rule. Python, TypeScript and Scala can have code directly in a file or class.
  Which lines the place has in Go is [below](#where-it-comes-from). For the other languages it's open.
- **`name`** has what is around the function, such as `Session.send` for a method in a class, `outer.inner` for a function inside another, or `(*Server).Start` in Go. In TypeScript,
  a function kept in a variable or property gets its name.
- **`parameters`** has the types. In languages where a type can be left out, it's `""` for a parameter without one. In Python, `Literal["a"]` is `Literal` and `Annotated[int, b]` is `Annotated[int]`, as the rest is values and not types.
- **Nesting counts from the start of the function,** not from an `if` around it.
- **Matching a function with an older version,** when its lines can have changed, uses file, name and `parameters`. If those are equal, as for two `init` in one Go file, their order decides.
- **A function without a name has `""`,** which the CLI shows with its column, as `(no name, column 16)`, and adds nothing to the names of those inside it. No `function` at all means that the place is not in one that is listed.
- **Skipped files are listed,** with the reason `generated`, `excluded` or `broken`. `excluded` is for links, for what pejla never reads in that language, and for what [the repo leaves out](guide.md#leave-out-files).
- **`broken`** is a file that can't be parsed or measured, or that couldn't be compared with others to find copied code. So it can have problems that aren't listed, though some of its functions can be.
  It is always an error too, which says why. The format doesn't, as that text can contain code. A report with such a file is not complete, so it must not be sent to the server.
  A file that can't be opened, or is missing on disk, gives no report at all.
- **No code and no linter messages,** as a message can contain code. The reason for accepting is the only free text. **Decided:** it is sent to the server too,
  so that the UI can show why.
- **`format` goes up with every change,** also for a new field or rule name, and for what [`pejla report` sends with it](server.md#what-the-cli-sends-and-when). 2 added `broken`, 3 `people`, 4 `together`, 5 `commits` for a function, 6 `similar`, and 7 `limits`. A server takes only its own, and [answers all others with an error](server.md#what-the-cli-sends-and-when).

## What a review shows

`pejla review --all` has everything in the repo, as it is on disk.

For `pejla review --base`, `functions` has only those that the change touched. A changed doc comment counts. So does a change that makes a problem no longer accepted, such as removing a
`//nolint` above `package`. To see that, pejla also measures the old version of a changed file, if the new one has problems in functions that weren't touched, or copies.
If the old one was generated or doesn't parse, all problems in the file are shown that aren't accepted.
Here a function is matched with the old version by its place, as none of its lines changed. So it makes no difference if something around it got a new name.

If git doesn't have the old version of a changed file, as in a partial clone, the review is an error, as pejla never lets git download anything.

- Problems in the functions that a change touched.
- Problems for a whole file, or outside any function, in the files it touched.
- Copied code and similar functions, when a changed line is in one of the places, or when a change means that one of them is no longer accepted. The places that the change touched come first.
  A shorter copy that is mostly inside a longer one isn't listed by itself, so then the changed line can be just outside the lines of the place. So it can when most of two similar functions is a copy, as they are only listed as that. In Scala it can also be in equal code right before or after it. pejla reads all files in the repo for this, so
  one that is missing is an error, also if the change didn't touch it. One that can't be parsed is `broken`.

## Where it comes from

| | Values | First and last line | Accepted |
|---|---|---|---|
| Go | revive, built in, with limit 0, but 1 for `length` and `file-length`, as 0 turns those off. For nesting, one rule for each level | Go's parser | Go's parser finds the comments |
| Scala | pejla, from the tree that tree-sitter-scala gives. Not `cognitive` or `file-length` yet | The same tree | pejla's own comment, for all rules |
| Python | pejla, from the tree that tree-sitter-python gives. Not `cognitive` yet | The same tree | pejla's own comment, for all rules |
| TypeScript | pejla, from the tree that Microsoft's own parser gives. Not `cognitive` yet | The same tree | pejla's own comment, for all rules |

- **`copy` and `similar`** come from pejla's own check. The rules are in [counting rules](reference/counting-rules.md#copied-code).
- **`length` 1, and `arguments` without names,** come from Go's parser. revive can't give a length of 1, and counts `func f(int, string)` as 0 arguments.
- **`nesting`** in Go also covers functions in the first line of a statement, such as `if err := retry(func() error {...}); err != nil`. revive skips those, so pejla runs revive's rule on them.
- **`conditional`** is every `&&` and `||` in a whole condition, also in parentheses and in the arguments of a call. A function inside the condition is counted on its own. In Go,
  pejla counts with Go's parser, and outside any function the place is the whole file, with `line`. In TypeScript it only looks inside a function, and also counts `a ? b : c` and JSX inside the condition on their own. In Scala it only looks inside a `def`, and also counts a block, `if`, `match`, `try` and `for`
  inside the condition on their own.
- **A linter's own ignore comments** hide a problem completely, such as `//revive:disable`. pejla gives the linter a copy of those files where the
  comment does nothing. For Go it then runs revive once more with the comments on, and what disappears is accepted.
  That works only for what revive counts: `arguments` without names needs a `//nolint`, and `conditional` [pejla's own comment](#accepted-problems-in-go).

**Known gaps:**

- **Scala:** a file with a carriage return that has no newline after it is `broken`, as Scala and git count its lines differently. So is one that pejla can't parse, and that goes for [some valid Scala](languages.md#scala) too. It's the same with `--all`, and the other files are still checked.
  Generated files are measured, as Scala has no fixed text that says so. Code directly in a class or object is not measured.
- **TypeScript:** a file is `broken` in the same way if it has such a carriage return, a syntax error, or isn't UTF-8. What isn't measured is in [languages](languages.md#typescript).
- **XML in Scala:** when pejla looks for copied code, `//` and `/*` in the text of an XML literal are read as comments. The rest of the line, or all up to the next `*/`, is then not seen, and with a `/*` that never ends the file is `broken`. So it is with strings inside the code of other strings, more than 8 deep.
- **Files that `--base` misses in Go:** those marked `assume-unchanged` or `skip-worktree` in git.
- **Files moved out of `vendor`, `testdata` or a folder that [the repo leaves out](guide.md#leave-out-files)** with `git mv`: `--base` only sees the lines that changed, though none of the file was checked before. It's the same when `.pejla.yml` no longer leaves out a file.
- **Files that `--all` gets wrong in Go:** a folder with files marked like that, and then replaced by a link to another folder, is listed twice. Code in a folder that git still has as a submodule is left out.
- **Go functions kept in a variable** (`var run = func() {...}`) only get `nesting` and `conditional`, as revive doesn't measure the rest. Functions inside another
  value, such as `&cobra.Command{Run: func() {...}}`, are not listed. Their `nesting` and `conditional` problems are, without `function` and with the lines of the inner one, so
  a review shows them when anything in the file changed.

What to think of for TypeScript is in [the check on real projects](reference/format-check.md).

## Accepted problems in Go

What pejla finds itself, `copy`, `similar` and `conditional`, is accepted with pejla's own comment: `//pejla:accept copy; reason`, or `//pejla:accept copy, conditional; reason` for two of them. Nothing else accepts those three, and it accepts
nothing else. It can also have a space after `//`, but then Go shows it in the documentation of the function. Without the semicolon before the reason it does nothing.

For the others, `//nolint` works as in golangci-lint:

- **Names:** `//nolint` and `//nolint:all` accept everything that a linter finds. `//nolint:gocyclo,funlen` accepts what those linters measure.
- **Place,** also for pejla's own comment: it covers what starts on the line below the comment, if both start at the same column. That can be a function, a block such as an `if`, or the whole file when it's
  above `package`. In a function's doc comment it can be on any line. At the end of a line it covers that line.
- **Reason:** what comes after a second `//`.
- **Several deep blocks in one function:** `nesting` is accepted when all of them are.

Every golangci-lint linter that measures the same thing counts, whichever one pejla runs:

| Rule | Named | General |
|---|---|---|
| `complexity` | gocyclo, cyclop | revive, all, or no name |
| `cognitive` | gocognit | The same |
| `nesting` | nestif | The same |
| `length` | funlen | The same |
| `arguments`, `file-length` | None | The same |

A copy can go through several functions, types and so on. Then a place is accepted only when each of them has a comment, so that one for the first function doesn't hide the next. Imports before them don't need one.

To accept only `arguments`, use revive's own comment on the line above: `//revive:disable-next-line:argument-limit` and then the reason. Without `next-line` it covers the rest of the file.

revive is general as it has many rules, and most have nothing to do with size. Names of other linters, such as `errcheck`, are fine but accept nothing here.

## Accepted problems in Python, Scala and TypeScript

With pejla's own comment for every rule, as pejla does all the counting: `// pejla:accept nesting, copy; reason`, with a `#` first in Python. It always has names, so none is general. `scalafix:` and `eslint-disable` comments, `@SuppressWarnings` and `# noqa` do nothing.

- **It covers the definition below it,** such as a function or an object, and not what comes after that. Other comments and annotations can be between them. After code on the same line it does nothing.
- **The indentation says where a definition ends,** and not the parser, as copies are also found in files that it can't read. A definition ends before the first line that isn't indented more than its first one, unless that line starts with a closing bracket, `else` or something like that at the same indentation. If the comment
  is indented more than what comes after it, it does nothing. With tabs and spaces mixed, it can go wrong.
- **A function is accepted when its first line is covered.** A place with a copy is when most of it is, and what is left is shorter than the limit for `copy`, as a copy can start or end a bit outside the function. So in one that goes through several functions, each long one needs the comment.
- **Without the semicolon** before the reason, the comment does nothing if there is a reason.
- **`file-length`** is only accepted by a comment above all code in the file, and is only in Python and TypeScript.

## How well it's tested

On 2026-12-27, with throwaway scripts:

- **Go, on real code.** revive run as a program, and ast-grep for `conditional`, on five repos gave 29,713 functions and 7,871 problems in this format. A separate script checked that every problem points to exactly one function
  with the same value. The largest report, prometheus, was 2.9 MB, or 287 KB compressed.
- **Accepted in Go.** On 13 small cases, `//nolint` gave the same answer as golangci-lint 2.15.0, except where we also count a similar linter (cyclop for gocyclo). One difference in nesting:
  golangci-lint's nestif points at the outer `if`, and revive at the deep one, so a comment at the end of the outer line doesn't count here.
- **`general` is needed.** All seven accepted problems in prometheus came from comments about something else, such as `//nolint:revive // unexported-return`.
- **`conditional`** from 2 gave 1,031 problems, 3.5% of the functions. From 3 it would be 312.
- **`conditional` with Go's parser** has unit tests, but the numbers above come from ast-grep and can differ.
- **`copy`** was [compared with jscpd](reference/wrapping-linters.md#our-check-for-copied-code-2026-12-27) on five Go repos.
- **Ignore comments:** we changed `//revive:disable` and `jscpd:ignore-start` in a copy, and the problems came back. Marking those as accepted is tested on small cases for `//revive:disable`. We no longer plan to use jscpd.
- **Python, Scala and TypeScript:** [twelve real projects](reference/format-check.md). Functions, their values and the problems in them fit, but some fields were not tried, such as `accepted`.
