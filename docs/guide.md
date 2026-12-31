# Using pejla

`pejla review` lists the problems in the Go, Python, Scala and TypeScript functions that your change touched, or in the whole repo: too complex, too deeply nested, too long, and so on.
What each rule measures, and its limit, is in [the table of rules](format.md#rule-names).

**What doesn't work yet:**

- **Only Go, Python, Scala and TypeScript.** What works in each, and what doesn't, is in [languages](languages.md). In short: for Scala, the length of a file is not checked, and for Python and Scala pejla can't read a few files with unusual syntax. It always says which. Only files that end with `.py` or `.scala` are checked, so not `.pyi` or `build.sbt`. For TypeScript it's `.ts`, `.tsx`, `.mts` and `.cts`, so not JavaScript.
- **[The server](server.md) is new,** and not tried with real tokens and logins from GitHub.
- **pejla doesn't update itself.** [Install](#install) a newer release over the old one.

## Install

The only other thing you need is git. On Linux or a Mac, with Intel or ARM:

```sh
sudo mkdir -p /usr/local/bin
curl -sSfL "https://github.com/NissesSenap/pejla/releases/latest/download/pejla_$(uname -s)_$(uname -m).tar.gz" |
  sudo tar -xz --no-same-owner -C /usr/local/bin pejla
pejla version
```

- **The first release with programs is v0.2.0.** A 404 means that it isn't out yet, so [build it](#build-it-yourself), or that the newest release was just published. It can take ten minutes until that has its programs.
- **On Windows,** download `pejla_Windows_x86_64.zip` from [the releases](https://github.com/NissesSenap/pejla/releases), and put `pejla.exe` in a folder that is in your `PATH`.
- **On a Mac, use the command above and not the browser.** The programs are not signed with an Apple account, so macOS stops one that a browser downloaded. If you already did, run `xattr -d com.apple.quarantine pejla`.
- **To check the download,** get the archive and `checksums.txt` from the same release, and run `sha256sum --check --ignore-missing checksums.txt`, or `shasum -a 256` with the same options on a Mac.
- **The archive also has the licences** of pejla and of the code that is built into it, also the C library.
- **Nothing else is needed for Python, Scala and TypeScript,** neither Python itself, ruff, Java, Scalafix, Node nor ESLint. pejla only reads the files, so sbt, Gradle, npm or anything else makes no difference.

### Build it yourself

For a computer that has no ready-made program, or for changes that are not released yet. It needs git, the version of Go in [go.mod](../go.mod), and a C compiler such as gcc or clang, as the parsers for Python and Scala are written in C.
An older Go, from 1.21, downloads the right one by itself unless `GOTOOLCHAIN` is `local`.

```sh
git clone https://github.com/NissesSenap/pejla
cd pejla
go build ./cmd/pejla
```

The first build downloads about 65 MB and uses 430 MB of disk, as Microsoft's parser for TypeScript comes with all of its tests.
The program is then in that folder. If you get `build constraints exclude all Go files`, or `undefined` names in `tree-sitter`, Go found no C compiler.
Install one: `xcode-select --install` on a Mac, `gcc` on Linux, or [MinGW-w64](https://www.mingw-w64.org/) on Windows. Also check that `go env CGO_ENABLED` is 1.

## Review a change

Run it in your repo, with the branch you will merge into:

```console
$ pejla review --base origin/main
shipping.go:9 Shipping
  nesting 4, should be below 4, see line 14
  arguments 5, should be below 5
  conditional 3, should be below 3, see line 14

Problems: 3. Functions touched: 1.
Measured with revive 1.18.0 and pejla 0.0.0-20261227204606-2182cfd75427.
```

This is the function it's about. Line 14 is the inner `if`:

```go
func Shipping(orders []Order, home string, free, member bool, fee int) int {
	total := 0
	for _, o := range orders {
		if o.Weight > 0 {
			if o.Country == home {
				if o.Express && !o.Gift && !free && !member {
					total += 20
				}
			} else {
				total += fee
			}
		}
	}
	return total
}
```

- **The first line** is where the function starts. Below it is one line for each problem. A value at the limit is a problem too.
- **You don't have to commit first.** pejla reads the files on disk, also new ones that git doesn't know yet, and compares with the commit where your branch left `--base`.
- **You see all problems in a function you touched,** also those that were there before you. Functions you didn't touch are left out, with
  [a few exceptions](format.md#what-a-review-shows).
- **0 functions touched** means that no function was checked, not that the code is healthy. Are you on the right branch, with the right `--base`?
- **It's always the repo that the folder is in,** also in a git hook. If `GIT_DIR` is set to another repo, that is an error.
- **Copied code** is listed when you touched one of the copies, see [below](#copied-code).
- **In Go, generated files, `vendor` and `testdata` are skipped.** The output says how many files. In TypeScript it is generated files and `node_modules`. In Python and Scala only links are skipped, so [leave out](#leave-out-files) generated code such as `*_pb2.py` yourself.

`--json` gives [JSON](format.md) for scripts. It always has the [accepted problems](#accept-a-problem) too, so don't just count the problems in it.

### Copied code

pejla lists code that is the same in two or more places, from 10 lines and 75 words and signs. Comments and spaces make no difference, but one other name does. The places that you touched come first:

```console
$ pejla review --base origin/main
returns.go:3-19
shipping.go:3-19
  copy 17, should be below 10

Problems: 1. Functions touched: 1.
```

- **The number** is the lines of the longest place. A place can have only a part of the longest one, so look at the lines of each.
- **A copy can start or end in the middle of a line,** or in the middle of a function.
- **pejla reads all files in the same language in the repo for this,** also those you didn't change. So it is an error if one of them is missing, as in a sparse checkout, or can't be parsed.
  In the last case the other files are still compared. If a file is meant to be broken, [leave it out](#leave-out-files).

What counts as a copy is in [counting rules](reference/counting-rules.md#copied-code).

### Similar functions

pejla also lists functions that are nearly the same, from 10 lines, 75 words and signs, and 75% similar. Most of them were copied once and then changed a bit:

```console
$ pejla review --base origin/main
returning.go:3-18 returning
shipping.go:3-18 shipping
  similar 93, should be below 75

Problems: 1. Functions touched: 1.
```

- **The number** is how many percent of the words and signs in the longer function are also in the other one, in the same order. With more than two functions, it's for the two that are most similar.
- **Look at what differs.** If it is only a value or a type, one function can often do both. If they only look the same today and will change for different reasons, [accept it](#accept-a-problem) above each of them.
- **Functions that are mostly the same copy** are only listed as `copy`, and not here too.

How it is counted is in [counting rules](reference/counting-rules.md#similar-functions).

## Review the whole repo

To see the problems in all code, also what you haven't changed:

```sh
pejla review --all
```

It works like `--base`, with the same output and options, and also reads the files on disk. It doesn't need any git history. Files that git ignores are left out, and so is code in submodules.
It is an error if there are no Go, Python, Scala or TypeScript files to check, or if some are missing because of a sparse checkout.

## Fail instead of warn

Problems are only a warning, unless you add `--fail`:

| Exit code | When |
|---|---|
| 0 | No problems, or problems without `--fail` |
| 1 | Problems, with `--fail` |
| 2 | pejla couldn't check the code, with or without `--fail`. For example a file that doesn't parse, or a `--base` that git doesn't know |

If a file that pejla looks at can't be parsed, such as one with a syntax error, the others are still reviewed. The report then has a line with `NOT CHECKED` and the name of the file,
the error says what is wrong in it, and the exit code is 2. So a short list is not a good result when that line is there.
With `--base`, that also goes for files that you didn't change, if they are in the same language as one that you did change. pejla compares your code with all of them.

## Accept a problem

Some code is best left as it is. Say so in a comment, with the reason. This is how in Go, and [Python, Scala and TypeScript are below](#in-python-scala-and-typescript). The comment is above the function, and the reason after a second `//`, or after a semicolon in pejla's own comment:

```go
//nolint:nestif // the rules read best in one place
func Shipping(orders []Order, home string, free, member bool, fee int) int {
```

pejla then leaves that problem out, also for `--fail`, and says how many it left out. `--accepted` shows them, and `--fail` then counts them too:

```console
$ pejla review --base origin/main --accepted
shipping.go:10 Shipping
  nesting 4, should be below 4, see line 15, accepted: "the rules read best in one place"
  arguments 5, should be below 5
  conditional 3, should be below 3, see line 15

Problems: 3. Functions touched: 1.
Measured with revive 1.18.0 and pejla 0.0.0-20261227204606-2182cfd75427.
```

| To accept | Write above the function |
|---|---|
| `complexity` | `//nolint:gocyclo // reason` |
| `nesting` | `//nolint:nestif // reason` |
| `length` | `//nolint:funlen // reason` |
| `arguments` | `//revive:disable-next-line:argument-limit reason`, on the line just above `func` |
| `conditional` | `//pejla:accept conditional; reason`, above the function or the statement with the condition, or at the end of the line for an `else if` |
| `copy` | `//pejla:accept copy; reason`, above each of the copies |
| `similar` | `//pejla:accept similar; reason`, above each of the functions |
| `file-length` | `//nolint:revive // reason`, on the line just above `package`. This accepts every rule in the whole file |

- **A copy is accepted when all its places are,** as it's one problem. So are similar functions. If a place goes through several functions, each of them needs the comment.
- **Several problems in one function:** put the names in one comment, such as `//nolint:gocyclo,nestif // reason`. Of several `//nolint` comments above each other, only the first counts.
- **`pejla:accept` is for what pejla finds itself,** and in Go works only for those three. `//nolint` is for what a linter finds, and does nothing for them, also without a name. So if you run golangci-lint with `dupl` too, that needs a `//nolint:dupl` as well.
- **`//nolint:revive` accepts all the other rules** for the code it covers, as `file-length` has no name of its own. pejla then adds a line that says "Accepted by a comment that doesn't name what it accepts".

`//nolint` without a name accepts everything from a linter, so avoid it. There is more in [accepted problems in Go](format.md#accepted-problems-in-go).

### In Python, Scala and TypeScript

pejla does all the counting itself, so every rule has pejla's own comment. It goes above the function, with the reason after a semicolon:

```scala
// pejla:accept arguments; the callers have all of them
def price(a: Int, b: Int, c: Int, d: Int, e: Int): Int = a + b + c + d + e
```

- **The names** are the rules in the output: `complexity`, `nesting`, `arguments`, `length`, `conditional`, `copy`, `similar` and, in Python and TypeScript, `file-length`. Put a comma between several.
- **Don't forget the semicolon.** Without it the comment does nothing if there is a reason.
- **It covers the function, class or object below it,** and everything in that. Annotations and other comments can be between them. At the end of a line with code it does nothing.
- **For `file-length`** the comment is above all code in the file, in Python also above the docstring.
- **In Python it starts with `#`,** as in `# pejla:accept arguments; reason`, and goes above the decorators or between them and `def`. `# noqa` does nothing, so if you also run ruff, that needs its own comment.
- **In TypeScript, only pejla's own comment counts.** `eslint-disable` does nothing here, so if you run ESLint with similar rules, you need that too.
- **Did you use `scalafix:ok Pejla.nesting` before?** pejla no longer reads Scalafix's comments, nor `@SuppressWarnings`, so write `pejla:accept nesting; reason` instead.

There is more in [accepted problems in Python, Scala and TypeScript](format.md#accepted-problems-in-python-scala-and-typescript).

## Leave out files

For code that nobody will clean up, such as old examples or generated Scala, put a file called `.pejla.yml` in the root of the repo:

```yaml
exclude:
  - legacy               # a folder in the root, with everything in it
  - api/client.go        # one file
  - '**/generated'       # folders with this name, anywhere
  - '**/*Messages.scala' # files with this ending, anywhere
```

- **Paths start at the root of the repo,** with `/` between folders on Windows too. Unlike in `.gitignore`, a name without `**/` first only matches in the root.
- **`*`** is anything within one name, and **`**`** is any number of folders. A pattern that starts with `*` needs quotes, as YAML otherwise reads it as something else.
- **pejla doesn't read the files at all.** So they are not compared to find copied code either, and one that doesn't parse is no longer an error.
- **It works the same in `review` and `report`,** but `report` reads the file from the last commit, so commit it first. After you add a pattern, the score on [the server](server.md) can go up without any code getting better.
- **The output says how many files were skipped,** and `--json` lists them.
- **When you take a pattern away, or move a file out of an excluded folder,** `--base` still only lists problems in the functions you touched, though nobody saw the others before. Use `--all` to see them.
- **A setting that pejla doesn't know is an error,** with exit code 2, so that a misspelled one is noticed.

For a single function, [accept the problem](#accept-a-problem) instead, so that new ones in the same file are still found.

## Change the limits

The same file can change the limits of [the rules](format.md#rule-names), for every language in the repo:

```yaml
limits:
  length: 100    # lines in a function
  conditional: 4 # && and || in one expression
  similar: 85    # percent
```

- **Only write those that you change.** The others follow pejla, and [differ a little between languages](reference/counting-rules.md#limits).
- **The limit is the first value that is a problem,** so `arguments: 6` allows 5.
- **`similar`** goes from 50 to 100. Low values take longer: with 50, `review --all` in Angular took a minute instead of 10 seconds. **`copy`** is lines, also for how long similar functions must be. Both rules still need about 75 words and signs, so a lower `copy` only finds code with long lines.
- **`cognitive` can't be set,** as pejla has no limit for it yet. Nor does a limit for `file-length` do anything in Scala, where files aren't measured.
- **It works the same in `review` and `report`,** and `report` reads the file from the last commit. [The score](server.md) is counted with your limits, so higher ones give a better score without better code. The server shows which limits a repo has changed.
- **After you lower a limit,** `--base` still only lists problems in what you touched: a function, the lines of a copy, or a file for other problems outside functions. Use `--all` to see the others.

For one function that is fine as it is, [accept the problem](#accept-a-problem) instead.

## In CI

For GitHub Actions, save this as `.github/workflows/pejla.yml`:

```yaml
name: pejla
on: pull_request
permissions:
  contents: read
jobs:
  review:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
        with:
          fetch-depth: 2 # the merge commit and its parents. The first parent is the base branch
      - name: Install pejla
        working-directory: ${{ runner.temp }}
        run: |
          curl -sSfLO "https://github.com/NissesSenap/pejla/releases/download/$VERSION/pejla_Linux_x86_64.tar.gz"
          echo "$SHA256  pejla_Linux_x86_64.tar.gz" | sha256sum -c
          sudo tar -xzf pejla_Linux_x86_64.tar.gz --no-same-owner -C /usr/local/bin pejla
        env:
          VERSION: '' # the name of a release, such as v0.2.0 or later
          SHA256: '' # for pejla_Linux_x86_64.tar.gz, from checksums.txt in that release
      - run: pejla review --base HEAD^1 --github
```

- **`--github`** shows each problem that nobody accepted as a warning on its line in the pull request, and the whole report in the job summary. GitHub shows only 10 warnings from a step, so with more problems the last one says how many are left.
- **Problems don't fail the job,** only code that pejla can't check does, and that error is shown on the pull request too. Add `--fail` if problems should too.
- **Fill in `VERSION` and `SHA256`** from [the releases](https://github.com/NissesSenap/pejla/releases). Then a new release can't change your results until you choose it, and the job stops if the file isn't the one you chose.
- **On a runner with ARM,** use `pejla_Linux_aarch64.tar.gz`. In other CI, the program runs on any Linux, as it needs no libraries, only git. As root, leave out `sudo`.
- **`git: exit status 128: fatal: Needed a single revision`** often means that the checkout has too little history, so check `fetch-depth`.

## See what the server would get

`pejla report` measures the last commit on main and sends the numbers to [a server](server.md#running-it) of your own. To see what would be sent:

```sh
pejla report --dry-run
```

- **It sends** names of files and functions, the types of parameters as they are written, numbers, how many commits touched each file and function in the last 12 months, which files change together, and the reasons for accepting problems. Never code. [All of it](server.md#privacy).
- **It reads the last commit,** and not the files on disk.
- **It is an error** if any file can't be parsed, or if the clone doesn't have all of git's history. In GitHub's checkout, set `fetch-depth: 0`.
- **Without `--dry-run`** it only works in GitHub Actions, or with [a server on the same computer](server.md#trying-it-on-one-computer). [The workflow](server.md#what-the-cli-sends-and-when) is in the design.

## With a coding agent

The [skill](../skills/healthy-code/SKILL.md) tells an agent to run the check before and after it changes code, how to fix what it finds, and when it may accept a problem.
It is for work where healthy code is part of the goal: a refactoring, a clean-up, a feature or a larger fix. For a small fix or one small function, an agent should make only that change,
and leave the skill and the old problems alone, unless you ask for more. With `--fail` in CI, such a fix fails if the function already had a problem.

For Claude Code, run this in your repo:

```sh
mkdir -p .claude/skills/healthy-code
curl -sSfL -o .claude/skills/healthy-code/SKILL.md https://raw.githubusercontent.com/NissesSenap/pejla/main/skills/healthy-code/SKILL.md
```

Other agents that read `SKILL.md` files have their own folder for them.

The skill works with any check, so tell the agent which one you use, in `CLAUDE.md` or `AGENTS.md`:

```markdown
Code health check for Go, Python, Scala and TypeScript, for refactorings, clean-ups, features and larger fixes. Skip it for a small fix or one small function,
unless the user asks for better code too. Before the first edit, `pejla review --all` lists the problems that are already in the repo.
After each change, and before you say that you are done, run `pejla review --base origin/main`. It only lists functions that
this branch has touched. For a refactoring or clean-up, add `--accepted` to both, to also see the problems that someone accepted.
If `pejla` is missing, install it: https://github.com/NissesSenap/pejla/blob/main/docs/guide.md#install
```

To let an agent ask about all your repos, without cloning them, see [the server](server.md#asking-from-a-coding-agent). So far that is only for a server on your own computer.

For cleaning up a lot of old code, read [large refactorings](large-refactorings.md) first.
