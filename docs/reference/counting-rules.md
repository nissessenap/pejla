# Counting rules and limits

The rules our tests used. Two linters can count the same function differently, so compare tools only after checking this.

## Limits

CodeScene's [default limits](https://helpcenter.codescene.com/articles/6084507-what-are-the-default-threshold-values-for-different-programming-languages),
from its rule files downloaded in December 2026. The file for JavaScript stands in for TypeScript, which had none of its own.

| Limit | Go | Scala | Python | JavaScript | In our tests |
|---|---|---|---|---|---|
| Complexity of a function | 9 | 9 | 9 | 9 | 9 or more is a problem |
| Nesting | 4 | 4 | 4 | 4 | 4 or more |
| Arguments, at most | 4 | 4 | 4 | 4 | 5 or more |
| Lines in a function | 80 | 70 | 70 | 70 | 80 or more, also in Scala |
| Lines in a file | 1,000 | 600 | 600 | 1,000 | not tested |
| Average complexity in a file | 5 | 4 | 4 | 4 | not tested |
| Arguments of a constructor | 5 | 5 | 5 | 5 | not tested |
| `&&` and `\|\|` in one condition | 2 | 2 | 2 | 2 | not tested, and 3 in pejla |
| Bumpy road: blocks, with nesting of | 2, 2 | 2, 2 | 2, 2 | 2, 2 | not tested |
| Copied code: from lines, similar | 10, 75% | 10, 75% | 10, 75% | 10, 75% | By number of tokens instead: `dupl` 150, CPD 75 |

**Where pejla's plan differs from CodeScene's limits:**

- **Copied code:** pejla has two rules, `copy` for code that is exactly the same and `similar` for [functions that are at least 75% similar](#similar-functions). CodeScene has the same 10 lines and 75%, but doesn't say how
  it works out the percentage, so other functions can be on the list. Its docs say that it looks for copies that are [changed together](https://codescene.io/docs/guides/technical/code-health.html), and pejla doesn't look at that.
- **Short copies:** both rules also need 75 tokens. Copies of 50-75 tokens were mostly argument lists in Scala. Similar functions with fewer were often only a call to another function with its many arguments.
- **Arguments of a constructor:** the same limit as for other functions, so from 5 and not 6, as the linters have one limit for both, and our Scala rule does the same. In Scala the arguments of the class itself are not
  measured, only those of extra constructors (`def this`).
- **Long conditions:** from 3 `&&` and `||`, where CodeScene [says 2 or more](https://codescene.com/cloud-release-notes/release-notes-may-2023). With 2, pejla listed conditions such as `a && b && c`, which most people
  read without trouble, and a long list hides what matters. In seven public repos (GitLab's cli, prometheus, Django, GitBucket, cromwell, Angular and Excalidraw), 3,508 functions outside tests have 2 or more, and 1,208 have 3 or more. **Decided on 2026-12-29.**
- **Where a long condition can be:** in any expression, also a `return`, as it is as hard to read there. CodeScene [describes it](https://codescene.io/docs/guides/technical/code-health.html) as one inside an `if`, `for` or `while`.
- **No rule yet:** average complexity in a file, bumpy road, the second, higher limits, and lines in a file for Scala. Bumpy road gave too many hits in our test. The others are not started.

CodeScene's rule files don't say if a value exactly at the limit counts. Counting it is our choice, except for arguments, where the name says that 4 is the most allowed, and long conditions, where the release notes say 2 or more.

Copied code "75%" means that two functions can differ a little and still count. A token is a word or sign in the code.

CodeScene has 23 rules, and no cognitive complexity among them. It gives a second, higher limit for some of them, such as 500 lines in a function.
In Scala, copies of 50-75 tokens were mostly argument lists. From 75 they were blocks that could be a function.

## Go

- **Complexity:** as gocyclo v0.6.0. 1, plus one for each `if`, `for`, `case`, `&&` and `||`. `default` adds nothing.
- **Cognitive complexity:** as gocognit v1.3.0.
- **Nesting:** the body is 0. `if`, `for`, `switch`, `select` and a closure add 1. `else if` and `case` add nothing.
- **revive differs,** and is what pejla uses: `default` adds 1 to complexity, `else if` adds a level, and a closure starts again from 0.
- **Arguments:** `a, b int` is 2. The receiver is not counted.
- **Length:** first with every line, then without comments and blank lines. Otherwise deleting comments is a "fix".
- **What is a function:** declared functions, and function literals directly in a package-level `var`. Closures in other values, such as
  `&cobra.Command{Run: func...}`, were not measured on their own. Five in the test repos were over a limit and invisible.

## Scala

- **Complexity:** 1, plus one for each `if`, `while`, `do`, `case`, guard in a `for`, `&&`, `||`, and `for` without `yield`. A `case` that matches everything
  (`case _`, `case x`) adds nothing, unless it has a guard. The guard of a `case` adds nothing by itself. `for ... yield` adds nothing, as it is `map` and `flatMap`.
- **Nesting:** `if`, `match`, `while`, `do`, `for` without `yield`, `try`, and a function with two or more `case`s add 1. A lambda adds nothing, so that
  HTTP routes don't look deep. `{ case (a, b) => ... }` adds nothing, as it only takes a pair apart.
- **Arguments:** all lists together, except `implicit` and `using`. Methods marked `override` are left out, as their author can't change the arguments.
- **Length:** lines with code in the body, not comments. The arguments and the braces around the body don't count. Every line of a string does, also blank ones, but blank lines in XML don't.
  `def f = a` is 1, where a Go function on one line is 0. CodeScene doesn't say how it counts.
- **Conditional:** every `&&` and `||` in one expression, also in parentheses and in the arguments of a call. As in Go, a function inside it is counted on its own. So is what
  Go can't have inside an expression: a block, `if`, `match`, `try` and `for`.
- **What is a function:** every `def`. A `def` inside another counts on its own. `val route = ...` was not measured.

## Python

- **Complexity:** 1, plus one for each `if`, `elif`, `while`, `for`, `except`, `case`, `and`, `or`, `a if b else c`, and `if` in a comprehension. A `case` that matches everything
  (`case _`, `case x`) adds nothing, unless it has a guard. The `for` in a comprehension adds nothing, as it is `map`, and neither does the `else` of a loop or a `try`.
- **Nesting:** `if`, `while`, `for`, `try` and `match` add 1. `elif` is as deep as its `if`, but an `if` inside an `else` is one deeper. `with` adds nothing, as it is no choice or loop: it is Python's way to close a file.
- **Arguments:** all but the `self` or `cls` of a method, also `*args` and `**kwargs`. Functions with `@override` or `@overload` are left out, as another function decides their arguments. ruff does the same.
- **Length:** lines with code in the body. Comments and docstrings don't count, or deleting them would be a "fix". Every line of other strings does. `def f(): return a` is 1.
- **Conditional:** every `and` and `or` in one expression, also in parentheses and in the arguments of a call. A `lambda`, a comprehension and `a if b else c` inside it are counted on their own.
- **Length of a file:** every line, as in Go, also blank ones, comments and docstrings. From 600 it is a problem.
- **What is a function:** every `def`. A `def` inside another counts on its own, except that its lines are also lines of the outer one. A class in a function is a part of it. A decorator isn't, but a change to one touches the function.

## TypeScript

As ESLint's own rules, unless it says otherwise:

- **Complexity:** 1, plus one for each `if`, `for`, `while`, `do`, `case`, `catch`, `a ? b : c`, `&&`, `||`, `??`, `&&=`, `||=`, `??=`, `?.` and default value. `default` adds nothing. The rule is `complexity`.
- **Nesting:** `if`, `for`, `while`, `do`, `switch`, `try` and `with` add 1, and `else if` adds nothing. A function inside starts again from 0. The rule is `max-depth`.
- **Arguments:** also those with a default value, and `...rest`. `this` is only a type, and not counted. Methods marked `override` are left out, as in Scala. The rule is `max-params`.
- **Length:** as in Scala, lines with code in the body, without its braces. ESLint's `max-lines-per-function` counts from the first line of the function, and our test takes that away.
- **Conditional:** every `&&` and `||` in one expression, as in Scala, and not `??`. A function, a class, `a ? b : c` and JSX inside it are counted on their own. ESLint has no such rule, so our test has one.
- **Length of a file:** every line, as in Go.
- **What is a function:** everything with a body that can be called: also methods, getters, constructors and each `=>`. A function inside another counts on its own.

**`?.`, `??` and default values are in ESLint's count, and are debatable.** In vue, excalidraw, trpc and nest they make it 1,375 problems with complexity, and 1,092 without.

## Copied code

The same for every language, apart from what a comment and a string look like, and where a function starts:

- **A copy** is the same tokens in the same order: at least 75, and 10 lines in at least one of the places. Comments, line breaks and spaces make no difference, except that signs without a space between them are
  one token: `*-` and `* -` differ.
- **A token** is a word, a sign such as `:=` or `{`, or a whole string, however many lines it has. So a long text copied by itself is not copied code. In Scala that goes for all of `s"..."`, with the code in it, in Python for `f"..."` and in TypeScript for templates. The text between two tags in JSX is one token too, and line breaks and spaces in it make no difference. Indentation makes no difference, also not in Python. jscpd looks inside strings.
- **Lines** are counted from the first to the last, also blank ones and comments. The first and last one can be only partly the same, so a copy often starts in the
  middle of a line. `column` says where.
- **The next function is left out** when only its start is the same, as with the word `func`, unless that part is big enough to be a copy itself, or the rest is too small without it. The same goes for the end of the one before. This also
  counts for `type`, `var`, `const` and `import` in Go, and is the only grammar that the check knows. It needs code formatted with gofmt.
  In Python it is `def` and `class`, with decorators before them.
  In Scala it is `def`, `class`, `object` and `trait`, with words such as `private` before them.
  In TypeScript it is `function`, `class`, `interface`, `enum` and `namespace`, and also `import`, `export`, `const`, `let` and `type` first on a line without indentation.
  The check can't tell a local `def` from the next function, so a copy can be listed from there, without what is above it. A change above it still lists the copy, unless that is only a few words.
- **One problem for all places with the same code.** If a third place has only a part of a long copy, it's listed with the long copy, with its own lines. If two long copies share a part, they are still
  two problems, and other places with that part go with one of them.
- **In code that repeats itself,** such as a table with many equal lines, one part is a copy of another. The places can overlap, but none has more than half of its code in another one.

## Similar functions

The same for every language, with the tokens that the check for copies uses:

- **How similar two functions are** is how many percent of the tokens in the longer one are also in the other, in the same order, with anything in between. It is rounded down. From 75 it is a problem.
- **Both have at least 10 lines and 75 tokens,** from the first to the last line. The comments above don't count.
- **Names and strings must be the same to count.** But most tokens are signs and words that every function has, so two functions that do the same with other names are often at 75% or more. So are functions that only have the
  same shape, such as those that set up a command with its flags.
- **A problem has one function and all that are similar to it.** The others don't have to be similar to each other. A function can be in several problems, and each one with a similar function is in at least one. The value is that of the two most similar.
- **Not listed again:** two functions where most of both is the same part of a `copy`, and functions inside two others that are similar. A change anywhere in the first two lists the copy, also outside its lines.
- **Thousands of nearly equal functions take time and memory:** 4,000 of them took 6 seconds and 700 MB. That is mostly generated code, which is best [left out](../guide.md#leave-out-files).
- **It finds all of them.** No pair is skipped to save time. pejla sorts out most pairs early as they have too few rare words in common, and a test compares the result with the simplest way to do it.

What it found on 2026-12-29, outside tests:

| Repo | Similar functions, problems | Largest problem, functions | Copies, problems | `review --all` before | After |
|---|---|---|---|---|---|
| [cli](https://gitlab.com/gitlab-org/cli) `2aa6d7483ba8` | 119 | 47 | 119 | 2.2 s | 2.4 s |
| [prometheus](https://github.com/prometheus/prometheus) `af9983c9b63d` | 208 | 25 | 211 | 2.9 s | 3.1 s |
| [Django](https://github.com/django/django) `e93b008b14dc` | 71 | 10 | 22 | 5.5 s | 5.5 s |
| [GitBucket](https://github.com/gitbucket/gitbucket) `3413a51a9f64` | 31 | 5 | 23 | 0.7 s | 0.7 s |
| [cromwell](https://github.com/broadinstitute/cromwell) `a7bc23e0b7ae` | 78 | 11 | 78 | 1.9 s | 2.1 s |
| [Excalidraw](https://github.com/excalidraw/excalidraw) `65d0ecd9010e` | 62 | 10 | 48 | 1.7 s | 2.0 s |
| [Angular](https://github.com/angular/angular) `712a14a9a12f` | 338 | 15 | 318 | 6.7 s | 8.8 s |

The times are the best of three, with 4 cores. In a random sample of 13 pairs, 11 were code that someone had copied and changed, or the same thing done for two types. The other two were commands in cli that only have the same shape: a
function that makes the command, with its texts and flags. So are the largest problems there. Tests have many more, such as 500 in cli.

## Generated and skipped files

Generated files were left out but listed. Go has a fixed text for it: `// Code generated ... DO NOT EDIT.` Scala has none, so we looked for similar words in the first
comment. `vendor`, `testdata` and folders starting with `.` or `_` were skipped. Test files were measured.
