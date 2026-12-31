# Architecture

What we have decided, how we think the rest will work, and what is open. Why pejla exists: see the
goal in the [README](../README.md#goal).

Each part is marked **decided**, **planned** (our best idea, not tested) or **open**. Only a person moves
something to decided.

## Start here

- **State:** `pejla review` works for Go, Python, Scala and TypeScript. The first version of the [server](server.md) is built and released as 0.1.0, but nobody uses it yet. The
  [skill for agents](../skills/healthy-code/SKILL.md) exists and works with any linter.
- **Next:** more of the UI, see [the way forward](#the-way-forward). For a new language, read [the format](format.md),
  [counting rules](reference/counting-rules.md) and [languages](languages.md) first.
- **What we know from tests:** the [reference pages](reference/README.md). They are results, not decisions.
- **Rules for the code,** such as how to call git: [CLAUDE.md](../CLAUDE.md).
- Code from the proofs of concept is not reused. Write it from scratch.

## The whole picture

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/overview-dark.svg">
  <img src="images/overview-light.svg" width="480" alt="On a laptop, you or an agent run pejla review. In CI, pejla review runs on the pull request, and pejla report on main after the merge. It sends numbers and no code to pejla serve, which saves them in Postgres and shows people what to fix first.">
</picture>

The same CLI runs on the laptop and in CI, so with the same versions they give the same answer.

## Decided

| What | Choice |
|---|---|
| Rules for Go | An existing linter, revive |
| Rules for all other languages | Our own, in pejla. A ready-made parser reads the code, and we only count. **Planned:** the parser that fits each language best, such as Microsoft's own for TypeScript. **Planned, and built:** tree-sitter for Python |
| revive's config | Ours, and not the repo's own. A small adapter turns our limits into its settings, and its output into [the format](format.md) |
| Go linter | [revive](https://github.com/mgechev/revive), built into pejla as a library and not run through golangci-lint |
| Nesting in Go | As revive counts it, also that each `else if` is one level deeper. pejla uses the same rule on [functions that revive skips](format.md#where-it-comes-from) |
| Parser for Scala | [tree-sitter](https://github.com/tree-sitter/tree-sitter-scala), so developers need neither Java nor Scalafix |
| Parser for TypeScript | Microsoft's own, which is written in Go since TypeScript 7. It is a dependency, through a [small module in this repo](../internal/typescript/bridge/README.md) that Go lets import it. So `go install` of pejla doesn't work, and people [download it or build it from a clone](guide.md#install) |
| Our own rules | Each language is compared with an established linter in end-to-end tests, such as Scalafix for Scala. [Languages](languages.md) says what each one supports and what is missing, with links to upstream issues |
| Copied code | A small check of our own in pejla, the same for all languages. It finds exact copies, and functions that are [at least 75% similar](reference/counting-rules.md#similar-functions). It is on for everyone, and people opt out with [a comment](guide.md#accept-a-problem) |
| Long conditions | pejla counts them, with the parser of each language. A problem from 3 `&&` and `\|\|`, and not from 2 as in CodeScene. [Why](reference/counting-rules.md#limits) |
| CLI, storage, UI | Our own |
| What leaves the repo | Metrics, and the names of [those who changed each file](server.md#what-the-cli-sends-and-when). Never code |
| How a repo proves who it is to the server | [GitHub OIDC](server.md#how-a-repo-proves-who-it-is), so no secrets in the repos |
| Container image | Built with [ko](https://ko.build) and pushed to GitHub's registry, ghcr.io, only for a [release](#releases). **Planned, and built:** [what is in it](server.md#running-it), and C linked into the program, so that the image needs no C library |
| Which repos may send to the server | Every repo in the GitHub organisations that the server lists |
| How people log in to the server | With GitHub, through [oauth2-proxy](server.md#how-people-log-in) in front of it. It is a ready-made program, and we don't build one. No shared password. In the first version, everyone who gets in sees all repos |
| Network calls to GitHub | [Two, for OIDC](server.md#how-a-repo-proves-who-it-is): `pejla report` asks for the token, and the server gets the public keys |
| Traces and metrics from the server | With OpenTelemetry's libraries, and not Prometheus's. Off until someone turns them on. **Planned, and built:** [OpenTelemetry's own settings](server.md#traces-and-metrics) turn them on, and the CLI has none |
| The server's logs | JSON, with Go's own logger |
| What the server shows first | A simple page, with bad code that changes often at the top |
| Accepted problems and the score | They lower it, so 10 means no exceptions |
| Skill for agents | Ships with pejla. Asks what a refactoring should achieve, and if public functions may change. Not for a small fix or one small function, unless the user asks for better code too |
| Fail or warn | Warn, with a setting in the CLI to fail. Turning pejla on must not break everyone's CI. An error always fails |
| Limits | Stay close to [CodeScene's](reference/counting-rules.md#limits), for each language. A different limit needs a reason, written down there |
| Changing limits | **Planned, and built:** [`limits` in `.pejla.yml`](guide.md#change-the-limits), with only those that the repo changes. **Planned, not built:** an organisation can set its own on the server. They go on top of pejla's, and the repo's on top of both |
| A value at the limit | Is a problem, so complexity 9 is |
| What people install | As little as possible. Go, Python, Scala and TypeScript need only pejla and git, as revive and the parsers are built in. **Planned:** the same for every other language |
| Language versions | Those that the language's own project still maintains, plus Scala 2.13. Not Scala 2.12, and only the latest TypeScript. [More about it](#which-versions-of-a-language) |
| Linter and parser versions | pejla chooses, as they are built in. So people can't pick another one, and we only test one |
| Accepting a problem | With the linter's own comment for what revive finds in Go, such as `//nolint`. For what pejla finds itself, see the next row. Agents and people may both do it, always with a reason. Agents only when every fix left would make the code worse |
| Accepting what pejla finds itself | With pejla's own comment, in every language: `pejla:accept copy; reason`. That is copies, similar functions and long conditions in Go, and every rule in Scala and TypeScript. **Planned, and built:** a linter's comment, such as `//nolint`, `scalafix:ok` or `eslint-disable`, does nothing for them |
| Leaving out files | In a general YAML file in the repo, where other settings can come later. **Planned, and built:** it is `.pejla.yml` in the root, and has [`exclude`](guide.md#leave-out-files), a list of patterns for `review` and `report`, and [`limits`](guide.md#change-the-limits). pejla always says how many files were skipped. A setting that it doesn't know is an error |
| Showing accepted problems | Two modes: with them, or without. The UI gets a filter for it |
| What a change touched | Whole functions. The language's parser says where they start and end |
| New, worse or existing | Not in the first version. Later, by comparing with the numbers that main has stored |
| MCP | Only on the server, only for reading, and only for questions about an organisation or a repo. For the code that an agent is working on, the command `pejla review` is enough. **Planned, and built:** [four tools](server.md#asking-from-a-coding-agent), only in `pejla serve --local` until the login is chosen |

We don't want to maintain parsers: every language has its own syntax, and it keeps changing. So in our own rules someone else's parser knows the syntax, and we only count.
The check for copies only needs to know words, signs, comments and strings.

What follows from this:

- revive must run so that accepted problems are still reported. [How](format.md#where-it-comes-from).
- The version of pejla decides the answer. New syntax in a language, or a new revive, needs a new release of pejla.
- **pejla needs a C compiler to be built,** as tree-sitter is written in C. So that nobody else needs it, releases have ready-made programs for Linux and Mac, on Intel and ARM, and for Windows on Intel.
  **Planned, and built:** [programs.yml](../.github/workflows/programs.yml) builds them for each [release](#releases), and first runs each one on its own kind of computer. A release doesn't wait for the one for Macs with ARM to be run, as GitHub often has no such Mac free. 0.1.0 is older than this, so it has none. They have checksums but no signature yet, which auto-update needs.
- **tree-sitter can't read all valid code.** Such a file is an error, as decided below. In public repos it was 7 of 9,304 files in Scala, and 1 of 9,954 in Python. The Scalafix rule stays in the repo, only to compare with.
- Near copies are only found when whole functions are similar. Reviewers missed near copies most in [our trials](reference/agent-trials.md#scala-three-files-from-gitbucket), so the skill still tells agents to look for the others.

## Releases

**Decided on 2026-12-29:** only a git tag that starts with `v` publishes anything. Go doesn't see a tag without it as a version. The first release was called 0.1.0, before this.

**Planned, and built:** a tag such as `v0.2.0` starts two workflows. One makes the release, with notes and programs, and the other pushes the container image.

```sh
git tag v0.2.0 origin/main
git push origin v0.2.0
```

- **It takes about ten minutes,** and the release is not shown before it has its programs.
- **Publishing a release on GitHub's page works too,** as that makes the tag. It is then shown at once, and gets its programs later, so the install command gives a 404 until then. With a tag without `v`, nothing is built. A draft with the same tag is published too.
- **Don't move a tag.** The programs of a release are never replaced, but the container image would be. Make a new version instead.
- **A tag with a `-` after the version,** such as `v0.3.0-rc1`, becomes a pre-release, which the install command doesn't choose.

## Known vulnerabilities

**Planned, and built:** [govulncheck](https://go.dev/doc/security/vuln/) finds known vulnerabilities in code that pejla calls, in its libraries and in Go itself.

- **In a pull request,** only one that the pull request adds stops the merge. So a new one in old code doesn't stop unrelated work.
- **On main,** a daily job keeps a list in an issue, also of those without a fix. It closes the issue when nothing is left.
- **Only the program for Linux on Intel is checked.** Code in a library that only runs on Windows, Mac or ARM can be missed.
- **`toolchain` in go.mod decides which Go we build with.** Nothing updates it by itself, so the issue is how we notice that a new Go is needed.
- **What is already released isn't checked.** A fix on main needs a new release to reach people.

## Which versions of a language

**Decided on 2026-12-28:** pejla supports the versions that the language's own project still maintains, plus Scala 2.13. Two exceptions, decided the same day:

- **Not Scala 2.12.** Its project still maintains it, but only with security fixes and support for new versions of Java.
- **Only the latest TypeScript.** Microsoft only fixes that one. Many repos are on an older one, so we also [test how much older code](languages.md#typescript) pejla can read, but promise nothing.

When a new version comes or an old one is dropped, the list changes with it.

What that means that day, from [Go](https://go.dev/doc/devel/release#policy), [Scala](https://scala-lang.org/development/), [Python](https://devguide.python.org/versions/) and [TypeScript](https://github.com/microsoft/TypeScript/wiki/TypeScript's-Release-Process):

| | Versions | In pejla |
|---|---|---|
| Go | 1.26 and 1.27 | Yes |
| Scala | 2.13, 3.3 LTS, 3.9 LTS and 3.10 | Yes |
| Python | 3.11 to 3.15 | Yes |
| TypeScript | 7.1 | Yes |

- **"Supported" is about the syntax.** pejla only reads the code, so it makes no difference which compiler builds it, or which libraries it uses.
- **It doesn't mean that every file can be read.** [Languages](languages.md) lists the gaps that we know of.
- **pejla doesn't look at which version a repo uses,** and has no setting for it.
- **A file with syntax that the parser can't read,** such as when it's too new, is `NOT CHECKED` with exit code 2. A parser can also [read valid code wrong](languages.md#scala) without an error, and then a number can be wrong.
- **Versions that are no longer maintained** often work too, as most old syntax is still valid. We promise nothing and don't test it, except for older TypeScript.

**How it is tested. Built for Go, Python and Scala:** end-to-end tests in CI, with a small file for each supported version that has the syntax it added. They check the numbers, and that the language's own compiler accepts the file. They come next to the comparison with a linter on public repos, as those may not use the newest syntax yet.
A weekly job opens an issue when a language has a new version, or drops one. [How it works](languages.md#versions).

## In one repo: from code to one list

**Planned,** and built for Go, Python, Scala and TypeScript. The CLI measures the languages it finds, and turns the result into one format.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/one-repo-dark.svg">
  <img src="images/one-repo-light.svg" width="480" alt="revive counts in Go, our own rules in other languages, and our own check finds copied code in all of them. The result is one format, which pejla review and pejla report use.">
</picture>

- `pejla review` measures the current code, and old code only to see what is no longer accepted. It lists every problem in the functions a change touches, and
  [a few more](format.md#what-a-review-shows). `git diff` tells which those are.
- `pejla review --all` lists the problems in the whole repo, as it is on disk.
- **Later it also says new, worse or existing.** Main stores the numbers for every function on each merge, starting when a repo
  joins. Review then compares with the commit the branch started from, so no old code is measured for that. Without stored
  numbers for that commit, it only lists the problems. A renamed or moved function will look new.
- Agents work from that list. **The goal decides which mode:**
  - *A small fix, or one small function:* no list. The agent makes only that change, and leaves old problems alone.
  - *Adding a feature, or a larger fix:* without accepted problems. The target is zero of the others, and pejla says how many were left out.
  - *Refactoring for the best possible code:* with them, as a 10 out of 10 has no exceptions. One that only has fixes that make the code worse stays accepted, and the 10 is missed.
- The score is an overview for people.
- **Decided:** a file that can't be parsed, or a linter that fails, is an error and never a pass. A skipped file is listed.
- **Planned, and built:** the error for one file doesn't stop the review of the others. The report names the file as not checked, and the exit code is still the one for errors. If a linter fails, there is no report.

**The format comes first,** as everything else builds on it. See [the format](format.md).

## From repos to the server

**Planned.** Each repo's CI sends its own metrics, and the server never reads the repo. The design, and what is decided, is in [the server](server.md).

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/server-dark.svg">
  <img src="images/server-light.svg" width="480" alt="A report goes from the repo's CI, past the login proxy, to pejla serve, which saves it in Postgres. Your browser reaches pejla serve through the login proxy.">
</picture>

The arrows are explained in [the design](server.md#the-picture).

- **What is sent:** commit and time; the entries above, for every function; for each file with functions or problems, how many commits
  touched it in each of the last 12 months. The names of those who changed each file, which files change together, and how many commits changed each function. No code and no email addresses.
- **First run:** the counts come from git's history, so hotspots work from day one. GitHub's checkout only gets the last commit unless
  told otherwise, so `pejla report` gives an error when history is missing. Trends for problems start that day.
- **Access:** each repo can only write its own data. Unknown fields are rejected, so that code isn't sent by mistake. The one free text is the
  reason for accepting a problem, so people shouldn't write anything secret there. Another format than
  the server's own gets a clear error.
- **Reading:** people log in with GitHub, through [oauth2-proxy](server.md#how-people-log-in). Later, login in pejla can show people only the repos that they can see on GitHub.
- **How repos start:** they add a workflow. Later, a GitHub Action makes it shorter. Rules for a whole
  organisation can't do it, as GitHub's required workflows don't run on push to main.

From this, the database can answer how a repo changes over time, and which files are both complex and often changed.

## Score

**Planned, and part of the work to find out.** The idea so far:

- One score from 1 to 10 for each category, such as complexity, nesting and length. The total uses the same formula with all of them together.
- It depends on how many functions there are. In our test, just adding up the problems gave every large repo about 1.
- The aim: fixing any problem raises the score, and 10 means no problems. That works for one file, but is not solved for a repo.
- There is a [formula for a repo](server.md#the-score), which the server uses.
- It is for people. We tested if it finds files that later get bug fixes, and file size did that better.

The formula for one file, examples, and numbers for five repos are in [hotspots and score](reference/hotspots-and-score.md).

## UI

**Planned.** Its job is to show where to focus, going down one level at a time:

1. **Organisation:** which repos are worst, and which are getting worse?
2. **Repo:** a map of hotspots, and the trend.
3. **File and function:** the problems, as an agent would see them.

The [first version](server.md#how-the-answer-is-shown) is simpler. It has the trend of the score, and [a map](server.md#the-map) of each repo.

## The way forward

| Step | Done when |
|---|---|
| 1. [The format](format.md), with a JSON example for each kind of problem | [Saved output](reference/linter-output.md) from all four languages fits, and every problem can be tied to a function or a file |
| 2. CLI for Go and Scala, with the skill and install instructions | Used for daily feature work and one large refactoring |
| 3. Server, `pejla report` and [a simple page](server.md#how-the-answer-is-shown) | A few repos send data on every merge, and the page shows them |
| 4. The rest of the UI | Someone uses it to choose what to fix |
| 5. Python and TypeScript | Same as step 2 |

Steps 4 and 5 are done at the same time, and have started. Steps 2 and 3 are built, but not yet used as the table says.

## Open

- **Should revive get a setting for `else if`?** A long flat chain looks deep. Suggestion: propose it to them if it's in the way.
- **Limits we have not tested with agents:** all but complexity, nesting, arguments, function length and copies. Cognitive complexity has no limit
  from CodeScene.
- **The scale of the score,** so that good and bad repos differ clearly.

## Later

- **Backfill:** measuring old commits, to get trends from before a repo started.
