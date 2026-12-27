# Using pejla

`pejla review` lists the problems in the Go functions that your change touched, or in the whole repo: too complex, too deeply nested, too long, and so on.
What each rule measures, and its limit, is in [the table of rules](format.md#rule-names).

**What doesn't work yet:**

- **Only Go.** There is a [rule for Scala](../scalafix/README.md) that you can run yourself, but pejla doesn't run it.
- **There is no server or UI,** and no `pejla report`.
- **There are no releases.** You build pejla from source, and it doesn't update itself.

## Install

You need git, and Go 1.21 or later. pejla is built with Go 1.27, which an older Go downloads by itself unless `GOTOOLCHAIN` is `local`.

```sh
go install github.com/NissesSenap/pejla/cmd/pejla@main
```

`@main` can give you a version that is behind, as Go's proxy remembers for a while which commit `main` was. If something in this guide is missing, such as `--all`,
skip the proxy for pejla:

```sh
GONOPROXY=github.com/NissesSenap/pejla go install github.com/NissesSenap/pejla/cmd/pejla@main
```

If the shell can't find `pejla` afterwards, add `$(go env GOPATH)/bin` to your `PATH`.

## Review a change

Run it in your repo, with the branch you will merge into:

```console
$ pejla review --base origin/main
shipping.go:9 Shipping
  nesting 4, should be below 4, see line 14
  arguments 5, should be below 5
  conditional 2, should be below 2, see line 14

Problems: 3. Go functions touched: 1.
Measured with revive 1.18.0 and pejla 0.0.0-20261227204606-2182cfd75427.
```

This is the function it's about. Line 14 is the inner `if`:

```go
func Shipping(orders []Order, home string, free, member bool, limit int) int {
	total := 0
	for _, o := range orders {
		if o.Weight > 0 {
			if o.Country == home {
				if o.Express && !free && !member {
					total += 20
				}
			} else if o.Weight > limit {
				total += 50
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
- **Copied code** is listed when you touched one of the copies, see [below](#copied-code).
- **Generated files, `vendor` and `testdata` are skipped.** The output says how many files.

`--json` gives [JSON](format.md) for scripts. It always has the [accepted problems](#accept-a-problem) too, so don't just count the problems in it.

### Copied code

pejla lists code that is the same in two or more places, from 10 lines and 75 words and signs. Comments and spaces make no difference, but one other name does. The places that you touched come first:

```console
$ pejla review --base origin/main
returns.go:3-19
shipping.go:3-19
  copy 17, should be below 10

Problems: 1. Go functions touched: 1.
```

- **The number** is the lines of the longest place. A place can have only a part of the longest one, so look at the lines of each.
- **A copy can start or end in the middle of a line,** or in the middle of a function.
- **pejla reads all Go files in the repo for this,** also those you didn't change. So it is an error if one of them is missing, as in a sparse checkout, or has a string or comment that never ends.

What counts as a copy is in [counting rules](reference/counting-rules.md#copied-code).

## Review the whole repo

To see the problems in all Go code, also what you haven't changed:

```sh
pejla review --all
```

It works like `--base`, with the same output and options, and also reads the files on disk. It doesn't need any git history. Files that git ignores are left out, and so is code in submodules.
It is an error if there are no Go files to check, or if some are missing because of a sparse checkout.

## Fail instead of warn

Problems are only a warning, unless you add `--fail`:

| Exit code | When |
|---|---|
| 0 | No problems, or problems without `--fail` |
| 1 | Problems, with `--fail` |
| 2 | pejla couldn't check the code, with or without `--fail`. For example a file that doesn't parse, or a `--base` that git doesn't know |

## Accept a problem

Some code is best left as it is. Say so in a comment above the function, with the reason after a second `//`:

```go
//nolint:nestif // the rules read best in one place
func Shipping(orders []Order, home string, free, member bool, limit int) int {
```

pejla then leaves that problem out, also for `--fail`, and says how many it left out. `--accepted` shows them, and `--fail` then counts them too:

```console
$ pejla review --base origin/main --accepted
shipping.go:10 Shipping
  nesting 4, should be below 4, see line 15, accepted: "the rules read best in one place"
  arguments 5, should be below 5
  conditional 2, should be below 2, see line 15

Problems: 3. Go functions touched: 1.
Measured with revive 1.18.0 and pejla 0.0.0-20261227204606-2182cfd75427.
```

| To accept | Write above the function |
|---|---|
| `complexity` | `//nolint:gocyclo // reason` |
| `nesting` | `//nolint:nestif // reason` |
| `length` | `//nolint:funlen // reason` |
| `arguments` | `//revive:disable-next-line:argument-limit reason`, on the line just above `func` |
| `conditional` | `//nolint:revive // reason`, above the statement with the condition, or at the end of the line for an `else if` |
| `copy` | `//nolint:dupl // reason`, above each of the copies |
| `file-length` | `//nolint:revive // reason`, on the line just above `package`. This accepts every rule in the whole file |

- **A copy is accepted when all its places are,** as it's one problem. If a place goes through several functions, each of them needs the comment.
- **Several problems in one function:** put the names in one comment, such as `//nolint:gocyclo,nestif // reason`. Of several `//nolint` comments above each other, only the first counts.
- **`revive` accepts all rules but `copy`** for the code it covers, as `conditional` and `file-length` have no name of their own. pejla then adds a line that says "Accepted by a comment that doesn't name what it accepts".

`//nolint` without a name accepts everything, so avoid it. There is more in [accepted problems in Go](format.md#accepted-problems-in-go).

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
      - uses: actions/setup-go@v7
        with:
          go-version: stable # not the version in your go.mod: pejla needs 1.27, and this action turns off the download of a newer Go
      - run: go install github.com/NissesSenap/pejla/cmd/pejla@main # better: a commit, see below
      - run: pejla review --base HEAD^1 --github
```

- **`--github`** shows each problem that nobody accepted as a warning on its line in the pull request, and the whole report in the job summary. GitHub shows only 10 warnings from a step, so with more problems the last one says how many are left.
- **Problems don't fail the job,** only code that pejla can't check does, and that error is shown on the pull request too. Add `--fail` if problems should too.
- **Choose the commit of pejla yourself:** replace `main` after the `@` with the newest one in [the list](https://github.com/NissesSenap/pejla/commits/main). With `@main`, a change in pejla can fail your build.
- **`git: exit status 128: fatal: Needed a single revision`** often means that the checkout has too little history, so check `fetch-depth`.

## With a coding agent

The [skill](../skills/healthy-code/SKILL.md) tells an agent to run the check before and after it changes code, how to fix what it finds, and when it may accept a problem.
For Claude Code, run this in your repo:

```sh
mkdir -p .claude/skills/healthy-code
curl -sSfL -o .claude/skills/healthy-code/SKILL.md https://raw.githubusercontent.com/NissesSenap/pejla/main/skills/healthy-code/SKILL.md
```

Other agents that read `SKILL.md` files have their own folder for them.

The skill works with any check, so tell the agent which one you use, in `CLAUDE.md` or `AGENTS.md`:

```markdown
Code health check for Go. Before the first edit, `pejla review --all` lists the problems that are already in the repo.
After each change, and before you say that you are done, run `pejla review --base origin/main`. It only lists functions that
this branch has touched.
Install: `GONOPROXY=github.com/NissesSenap/pejla go install github.com/NissesSenap/pejla/cmd/pejla@main`.
```

For cleaning up a lot of old code, read [large refactorings](large-refactorings.md) first.
