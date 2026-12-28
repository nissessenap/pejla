# Checking the format on real projects

**Since then:** Python and TypeScript [get our own rules](../architecture.md#decided), so "What to use instead" below no longer applies. The linters are still useful to compare with. For long conditions they count in other ways: sonarjs also counts `? :`,
and counts the arguments of a call on their own. ruff counts the parts and not the signs, so one more, and only looks at `if`.

**Question:** does what the linters print for Python, Scala and TypeScript fit [the format](../format.md)? Go was [checked before](../format.md#how-well-its-tested).

**Answer:** yes for functions, their values and the problems in them: no field has to be added for those. [Some parts](#not-tested) were not tried in the format. Some rules in the text must be clearer, and for Python and TypeScript **the linters alone are not enough**:
something must read the code to say where a function starts and ends. ast-grep did that well in this test. It was our test tool: which parser to use is open, and pejla should need as little as possible to install.

Tested on 2026-12-27, with throwaway scripts. These are results, **not decisions**. The eight changes below were added to the format the same day. The rest are suggestions.

## Changes to the format

| # | Change | Why | Languages |
|---|---|---|---|
| 1 | Say that `first_line` and `column` are where the function itself starts, after decorators | complexipy starts at the decorator, ruff at the name after `def`, eslint often at the `=>` | Python, TypeScript |
| 2 | Say that `name` has the classes and functions around it: `Session.send`, `outer.inner` | Without it, 7,860 of otoroshi's 18,537 functions share name and parameters with another in the same file. With it, 63 | Python, Scala, TypeScript |
| 3 | A TypeScript function gets the name of the variable or property it is stored in | eslint calls it only "Arrow function" | TypeScript |
| 4 | A parameter without a type is `""` in `parameters` | Python and JavaScript don't need types | Python, TypeScript |
| 5 | Nesting counts from the start of the function, not from an `if` around it | ruff counts from the outermost block, also outside the function | Python |
| 6 | One problem for each rule and function, with the highest value. It is accepted only when every place at the limit or over is | Linters report each deep block or long condition. Django has 124 functions with several deep nesting reports | All |
| 7 | For copied code with places of different length, `value` is the longest | Common: 377 of Django's 2,243 pairs, 435 of otoroshi's 1,949 CPD entries | All |
| 8 | Say what happens to a problem outside every function, also for nesting and arguments: `places` without `function` | Python, TypeScript and Scala have code directly in files and classes | All |

6 to 8 only write down what the format already allowed.

**Open:** a function inside another counts once in TypeScript and Scala, but in Python its complexity is also part of the outer function, as it is in Go for functions without a name. So complexity
can't be compared straight between languages.

## How we did it

1. Ran each linter with the limit 0, so that it reports every value.
2. Turned the output into a report in the format, and checked that every problem points to exactly one function with the same value.
3. Compared tools with each other: does the linter list the same functions as ast-grep, and do the nesting values agree?

Limits: complexity 9, nesting 4, arguments 5, length 70, conditional 2. Cognitive has no limit, so we used 15.

| Project | Commit | Functions | Problems | Report, compressed |
|---|---|---|---|---|
| psf/requests | `411597aec6a5` | 711 | 62 | 17 KB |
| pydantic/pydantic | `9b7d695f1a77` | 8,601 | 604 | 182 KB |
| django/django | `bb4be85f88aa` | 33,141 | 2,389 | 720 KB |
| pandas-dev/pandas | `e398c4f39b69` | 37,248 | 4,571 | 859 KB |
| Scala: bootzooka, gitbucket, cromwell, otoroshi, lila | [as before](README.md#test-repos) | 42,724 | 2,775 | 4-377 KB each |
| vuejs/core | `2f58b1377667` | 14,889 | 1,830 | 233 KB |
| excalidraw/excalidraw | `65d0ecd9010e` | 15,776 | 3,186 | 313 KB |
| microsoft/vscode: `base`, `editor`, `platform`, `code` and `server` in `src/vs`, 4,582 files | `cf7f2fc413db` | 157,099 | 22,551 | 2.9 MB |

These reports have only problems in functions, and [some fields are left out](#not-tested). VS Code's problems are slightly too few, [because of decorators](#typescript). Scala has no `cognitive` or `conditional`, as the rule from our earlier test doesn't measure them. File length and copies were looked at
in the linters' output, but not put in the reports. The part of VS Code is 43 MB before it is compressed, as all functions are listed.

## Python

ruff 0.17.8, complexipy 9.0.0, ast-grep 0.51.4, jscpd 5.4.4, pylint 4.2.1.

**Fits:** `complexity` and `arguments` from ruff, `cognitive` from complexipy. ruff and ast-grep found the same functions, except in one notebook that only ruff reads.
Each tool but pylint took less than 10 s for each project.

**Doesn't fit:**

- **complexipy can't say where functions are.** It lists no function inside another, has no column, and skips `.pyi` files and folders starting with a dot. In the four projects together, 177 of the problems
  ruff found would land on the outer function. It also drops comments at the end of a function, and counts decorators as part of it: pydantic has 130 functions of
  70 lines or more that way, but 84 when only the body counts.
- **ruff's nesting starts at the outermost block,** also when that is an `if` around the whole function. Then the problem points outside the function, and the value is too high.
  In the four projects together, that gave 11 functions a nesting problem they don't have. Otherwise it had the same problems in functions as when we counted the blocks ast-grep found. It missed one deep block outside functions in Django, and one in pandas.
- **ruff's `conditional` only looks at `if`,** and not inside `not (...)` or a comparison. In the four projects together it found 1,301, where ast-grep found 1,779 whole conditions.
- **A function inside another counts twice:** ruff and complexipy add its complexity to the outer one as well. revive does the same in Go, but only with
  functions without a name, and doesn't list those by themselves. eslint and our Scala rule count each function on its own.
- **`cognitive` is missing** for functions inside others. The format allows that.
- **File length:** ruff has no rule for it. pylint does, but took 95 s for Django and was stopped after 100 s in pandas. pejla should count the lines itself.

**Accepted:** `--ignore-noqa` compared with a normal run works, also for `# ruff: noqa` and `# ruff: disable`. pydantic had 15 accepted problems, all complexity. 12 name the rule. 3 write
`# noqa C901` without the colon, which accepts everything, so they are `general`. Only 2 of its 16 comments about complexity have a reason, in parentheses. The other three projects had none.
complexipy's own comment was only tested on a small file.

**Watch out:** with `preview` on, a syntax error has `"code": null`, otherwise `"invalid-syntax"`. Look at `name`, which is the same in both. Django has a file that is broken on purpose, in its tests. As a
parse error gives no report, **Django can't be measured until that file is excluded.**

**What to use instead:** ast-grep, or another parser, for where functions are, their names, nesting, length and conditions. ruff for complexity and arguments. complexipy for cognitive.

## Scala

The rule from our earlier test with Scalafix 0.14.10, ast-grep, jscpd, CPD 7.30.0 and Scalastyle 1.5.1 (the fork from beautiful-scala).

**Fits:** everything our rule measures. No file failed, no two functions started in the same place, and ast-grep found the same functions with a body.

**To know:**

- **1,942 methods have no body.** They get complexity 1, and can have a problem with arguments.
- **Code outside a `def`,** such as `val route = ...`, is not measured. About 55 of 1,000 long conditions were there. They fit as problems without a function.
- **Same name and parameters:** 192 functions share them with another in the same file, even with the names around them. Their order decides, as the format says.
- **Accepting works through Scalafix,** tested with a small rule on a small file. `scalafix:ok`, `scalafix:off` and `@SuppressWarnings` all hide the problem, with no trace in the output. So a rule
  must also write a complete list, and what is missing in Scalafix's output is accepted. [Our new rule](../../scalafix/README.md) does, and also counts long conditions. The reason comes after `;`. `@SuppressWarnings` has no place for one. **None of the five
  projects uses any of these,** so this is not tested on real code.
- **Where the rule points decides which comments work.** Pointing at the whole `def`, a comment on its first or last line accepts it, but one inside it doesn't.
- **Scala 3 must be named:** Scalafix read a small Scala 3 file only with `--scala-version 3`.
- **Scalastyle can't be used:** it failed on 1,568 of lila's 1,573 files, and gives no value for file length. pejla should count the lines itself.

pejla will check copied code and count long conditions [itself](../architecture.md#decided). So we didn't look further at jscpd, CPD and ast-grep for Scala.

## TypeScript

eslint 10.17.0, typescript-eslint 8.77.0, sonarjs 4.2.3, TypeScript 6.0.3, ast-grep 0.51.4, jscpd 5.4.4. typescript-eslint doesn't support TypeScript 7 yet.

**Fits:** the values, except `conditional`, and some functions with decorators. See below. With limit 0, `complexity` lists every function: the same numbers as ast-grep in all three projects.

**Doesn't fit:**

- **The last line can't be worked out from the length.** It was wrong for 1,547 of Excalidraw's 15,776 functions, 89 in Vue and 13 in VS Code. In the first two nearly all are arrow functions with
  arguments on several lines, as known before. With ast-grep's lines, every problem in the reports landed on one function.
- **Most functions have no name.** eslint gives none for 85% in Excalidraw. With the name of the variable it is 63%. The rest are mostly callbacks. Matching those with an older version by order is
  weak: one new callback moves all after it. This matters for the later new, worse or existing.
- **sonarjs counts `? :` too** in `conditional`. It found 1,548 in Excalidraw where only `&&` and `||` gave 1,113.
- **`length` counts the whole function,** with its first line and arguments, and not only the body.
- **Decorators:** eslint starts at them, ast-grep after them. So 149 functions in VS Code, 148 of them with a decorator, got no complexity or length in our report, and
  at least one problem is missing in the table above. pejla has to look for eslint's position also at the decorator.
- **Not functions:** `complexity` also reports the first value of a class field, and `max-params` reports types and `declare function`. The first should be left out, the second has no function.
- **A comment can change our limit:** `/* eslint complexity: ["error", 50] */` hides the problem, and it isn't in the list of accepted ones. A second run with `noInlineConfig` shows it.
  Seen on a small file. None of the three projects does it in code.

**Accepted:** in the output, with the reason. But not if the comment named the rule, so **pejla must read the comment to know if it is `general`.** Excalidraw had 48, all from `/* eslint-disable */` at the top
of three files, without a reason. Vue and the part of VS Code had none.

**Watch out:** eslint ends with 1 both for problems and for a file it can't read. Look for `fatal`. The setup in [linter setup](linter-setup/README.md) only reads `.ts`: add `.tsx`, `.mts` and `.cts`, and leave
out `.js`, `.mjs` and `.cjs`, which eslint includes by default.

**Time:** 39 s for Vue, 51 s for Excalidraw and 222 s for `platform` in VS Code, while the laptop was busy with other work.

**What to use instead:** ast-grep, or another parser, for where functions are, their names, length and conditions. eslint for the other values and for accepted problems.

## Python and TypeScript: copied code and long conditions

pejla will have [its own check](../architecture.md#decided) for copied code in all languages, and count long conditions itself in Go and Scala. This is what
the other two languages would need:

| | Needs | Works today |
|---|---|---|
| Long conditions | Something that reads the code. The same parser that finds the functions can do it | ast-grep. ruff and sonarjs count other things |
| Copied code | pejla's own check, taught to split Python and TypeScript into words and signs | jscpd: under 10 s for each project, and 53 s for all of VS Code |

What jscpd's output taught us. The first only matters if we use it, the other two also for our own check:

- **Its columns start at 0,** and its lines at 1. The format has 1 for both.
- **It gives pairs.** A block copied to many places becomes many entries: one in pydantic is in 94 pairs. They must be joined, or one problem is shown many times.
- **Two places can overlap** in the same file: 46 pairs in pandas.

## For all languages

- **Give the linters a list of files,** from `git ls-files -z --deduplicate --cached --others --exclude-standard` with the git settings in [CLAUDE.md](../../CLAUDE.md), without deleted files, submodules, and links that leave the repo. Then new files are included before `git add`. Each tool skips different ones: folders starting with a dot, files in `.gitignore`, `.pyi`. That way pejla knows what was skipped.
- **Check for parse errors in each tool's output.** The exit code doesn't tell them apart from problems, except in Scalafix.
- **ast-grep can't read some valid code:** it reported errors in 1 file in pydantic, 3 in lila, 2 in Vue, 6 in Excalidraw and 5 in the part of VS Code. It still found the same functions as the linters.
  By the rule in the format such a file is an error, which would be too strict here. **Suggestion:** a file the linter can't read is always an error. When only ast-grep reports one, leave out its values for
  the functions the error is in, and say so. The same list of functions is not enough, as nesting and length can still be wrong. This bends the rule in CLAUDE.md that a parse error is never a pass, so
  a person must decide.

## Not tested

- **Parts of the format.** The reports had no `linters`, `linter`, `accepted` or `skipped`, and no `parameters` for Python and TypeScript. Accepted problems were only looked at in the linters' output.
  Matching by parameters was only tried for Scala.
- **Most of VS Code.** A run on all 16,222 files was stopped after 3 minutes, so we ran 4,582 of them in parts.
- **pylint on pandas,** stopped after 100 s. Only its file length was run on real projects.
- **lizard, and the bumpy road rules,** as the format doesn't use them.
- **Accepted problems in real Scala code,** as nobody had any. Also accepted copies.
- **Skipped files.** We looked at which files the tools leave out, but wrote no list, and didn't look for generated files.
- **If the numbers are right.** We compared tools with each other for functions and nesting. Complexity, arguments and cognitive were taken as they are.
