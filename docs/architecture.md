# Architecture

What we have decided, how we think the rest will work, and what is open. Why pejla exists: see the
goal in the [README](../README.md#goal).

Each part is marked **decided**, **planned** (our best idea, not tested) or **open**. Only a person moves
something to decided.

## Start here

- **State:** `pejla review` works for Go and Scala. The first version of the [server](server.md) is built, but nobody uses it yet. The
  [skill for agents](../skills/healthy-code/SKILL.md) exists and works with any linter.
- **Next:** the rest of step 2 in [the way forward](#the-way-forward). Read [the format](format.md),
  [linter output](reference/linter-output.md), [linter setup](reference/linter-setup/README.md) and
  [wrapping linters](reference/wrapping-linters.md) first.
- **What we know from tests:** the [reference pages](reference/README.md). They are results, not decisions.
- **Rules for the code,** such as how to call git: [CLAUDE.md](../CLAUDE.md).
- Code from the proofs of concept is not reused. Write it from scratch.

## The whole picture

```mermaid
flowchart TB
  subgraph laptop["Laptop"]
    agent["Agent + skill"] <--> cli1["pejla CLI"]
  end
  subgraph ci["CI in each repo"]
    pr["Pull request:<br>pejla review"]
    main["Merge to main:<br>pejla report"]
  end
  subgraph server["Central server"]
    api["API"] --> db[("Postgres")]
    db --> ui["UI"]
  end
  agent -- "push" --> pr
  pr -- "merge" --> main
  main -- "metrics, never code" --> api
  ui --> people["People: what to<br>fix first?"]
```

The same CLI runs on the laptop and in CI, so with the same versions they give the same answer.

## Decided

| What | Choice |
|---|---|
| Rules for Go | An existing linter |
| Rules for Python, TypeScript and other languages | **Open:** existing linters, or our own as for Scala. Which parser our own would use is also open, see [languages](languages.md#not-built-yet-python-and-typescript) |
| Whose linter config | Ours, next to the repo's own linters. One small adapter for each linter turns our limits into its settings, and its output into [the format](format.md) |
| Go linter | [revive](https://github.com/mgechev/revive), built into pejla as a library and not run through golangci-lint |
| Nesting in Go | As revive counts it, also that each `else if` is one level deeper. pejla uses the same rule on [functions that revive skips](format.md#where-it-comes-from) |
| Rules for Scala | Our own, in pejla, as we found no linter that covers it well. [tree-sitter](https://github.com/tree-sitter/tree-sitter-scala) reads the code, so developers need neither Java nor Scalafix |
| Our own rules | Each language is compared with an established linter in end-to-end tests, such as Scalafix for Scala. [Languages](languages.md) says what each one supports and what is missing, with links to upstream issues |
| Copied code | A small check of our own in pejla, the same for all languages. It finds exact copies |
| Long conditions in Go and Scala | pejla counts them: with Go's parser, and tree-sitter's for Scala |
| CLI, storage, UI | Our own |
| What leaves the repo | Metrics, and the names of [those who changed each file](server.md#what-the-cli-sends-and-when). Never code |
| How a repo proves who it is to the server | [GitHub OIDC](server.md#how-a-repo-proves-who-it-is), so no secrets in the repos |
| Container image | Built with [ko](https://ko.build) and pushed to GitHub's registry, ghcr.io, only when a release is published. **Planned, and built:** [what is in it](server.md#running-it), and C linked into the program, so that the image needs no C library |
| Which repos may send to the server | Every repo in the GitHub organisations that the server lists |
| How people log in to the server | With GitHub, through [oauth2-proxy](server.md#how-people-log-in) in front of it. It is a ready-made program, and we don't build one. No shared password. In the first version, everyone who gets in sees all repos |
| Network calls to GitHub | [Two, for OIDC](server.md#how-a-repo-proves-who-it-is): `pejla report` asks for the token, and the server gets the public keys |
| What the server shows first | A simple page, with bad code that changes often at the top |
| Accepted problems and the score | They lower it, so 10 means no exceptions |
| Skill for agents | Ships with pejla. Asks what a refactoring should achieve, and if public functions may change. Not for a small fix or one small function, unless the user asks for better code too |
| Fail or warn | Warn, with a setting in the CLI to fail. Turning pejla on must not break everyone's CI. An error always fails |
| Limits | Stay close to [CodeScene's](reference/counting-rules.md#limits), for each language. A different limit needs a reason, written down there |
| A value at the limit | Is a problem, so complexity 9 is |
| Installing linters | As little as possible. Go and Scala need nothing but pejla and git. For other linters, pejla uses what is on the machine, and gives an error if something it needs is missing |
| Linter versions | pejla must be able to support several versions of the same linter, for those that people install themselves, such as eslint. revive and the Scala parser are built in, so there pejla chooses |
| Accepting a problem | With the linter's own way, such as `//nolint`. For what pejla finds itself, see the next row. Agents and people may both do it, always with a reason. Agents only when every fix left would make the code worse |
| Accepting what pejla finds itself | With pejla's own comment, in every language: `pejla:accept copy; reason`. That is copies, long conditions in Go, and every rule in Scala. **Planned, and built:** a linter's comment, such as `//nolint` or `scalafix:ok`, does nothing for them |
| Leaving out files | In a general YAML file in the repo, where other settings can come later. **Planned, and built:** it is `.pejla.yml` in the root, and has [`exclude`](guide.md#leave-out-files), a list of patterns for `review` and `report`. pejla always says how many files were skipped. A setting that it doesn't know is an error |
| Showing accepted problems | Two modes: with them, or without. The UI gets a filter for it |
| What a change touched | Whole functions. Go's parser says where they start and end |
| New, worse or existing | Not in the first version. Later, by comparing with the numbers that main has stored |
| MCP | After the CLI. Local checks over stdio. Possibly HTTP later, for data about the organisation |

We don't want to maintain linters: every language has its own syntax, and it keeps changing. The exceptions are small, and there so that people have less to install. In our own rules, tree-sitter knows the syntax, and we only count.
The check for copies only needs to know words, signs, comments and strings.

What follows from this:

- Linters must run so that accepted problems are still reported. [How, for each linter](reference/linter-output.md#problems-that-someone-accepted).
- pejla must always give a linter our config, so that it doesn't pick up the repo's own.
- For Go, the version of pejla decides the answer. A new revive, or new syntax in Go, needs a new release of pejla. The same goes for Scala and tree-sitter-scala.
- For linters that people install, two machines can have different linter versions and get different answers. pejla should show the versions, and
  say which ones it is tested with.
- **pejla needs a C compiler to be built,** as tree-sitter is written in C. Building in GitHub Actions worked on Linux (Intel and ARM), Windows and Intel Macs on 2026-12-28. ARM Macs are not tested, as GitHub had no free machine. Releases should have ready-made programs, so that nobody else needs the compiler.
- **tree-sitter can't read all valid Scala.** Such a file is an error, as decided below. In six public repos it was 7 of 9,304 files. The Scalafix rule stays in the repo, only to compare with.
- Near copies are not found. Reviewers missed those most in [our trials](reference/agent-trials.md#scala-three-files-from-gitbucket), so the skill still tells agents to look for them.

## In one repo: from linters to one list

**Planned,** and built for Go and Scala. The CLI runs the linters for the languages it finds, and turns their output into one format.

```mermaid
flowchart LR
  code["Code"] --> go["Go:<br>revive"]
  code --> scala["Scala:<br>our own rules"]
  code --> copies["Copied code:<br>our own check"]
  go --> format["One format"]
  scala --> format
  copies --> format
  git["git history"] --> hot["Hotspots"]
  format --> hot
  format --> review["review: problems in<br>what you touched"]
  format --> report["report: sent<br>to the server"]
  hot --> report
```

- `pejla review` runs the linters on the current code, and on old code only to see what is no longer accepted. It lists every problem in the functions a change touches, and
  [a few more](format.md#what-a-review-shows). `git diff` tells which those are.
- `pejla review --all` lists the problems in the whole repo, as it is on disk.
- **Later it also says new, worse or existing.** Main stores the numbers for every function on each merge, starting when a repo
  joins. Review then compares with the commit the branch started from, so no old code is linted for that. Without stored
  numbers for that commit, it only lists the problems. A renamed or moved function will look new.
- Agents work from that list. **The goal decides which mode:**
  - *A small fix, or one small function:* no list. The agent makes only that change, and leaves old problems alone.
  - *Adding a feature, or a larger fix:* without accepted problems. The target is zero of the others, and pejla says how many were left out.
  - *Refactoring for the best possible code:* with them, as a 10 out of 10 has no exceptions. One that only has fixes that make the code worse stays accepted, and the 10 is missed.
- The score is an overview for people.
- **Decided:** a file that can't be parsed, or a linter that fails, is an error and never a pass. A file that a linter skipped is listed.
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
  touched it in each of the last 12 months. No code and no author names.
- **First run:** the counts come from git's history, so hotspots work from day one. GitHub's checkout only gets the last commit unless
  told otherwise, so `pejla report` gives an error when history is missing. Trends for linter problems start that day.
- **Access:** each repo can only write its own data. Unknown fields are rejected, so that code isn't sent by mistake. The one free text is the
  reason for accepting a problem, so people shouldn't write anything secret there. A newer format than the
  server knows gets a clear error.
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

Step 3 can start while step 2 is in use, as trends need time to build up.

## Open

- **How does pejla support several versions of a linter?** Which versions, and for how long? What happens with one that isn't supported: an error, or a warning and an answer that can be wrong?
  How do we test them all? A new version can change its texts, and [pejla reads the values from those](reference/linter-output.md#what-this-means-for-the-format). Go and Scala have everything built in, so this waits for the next language. Suggestion: test a short list of versions in CI. For any other, show the version and say that it isn't tested, and give an error for output that pejla can't read.
- **Should revive get a setting for `else if`?** A long flat chain looks deep. Suggestion: propose it to them if it's in the way.
- **Limits we have not tested with agents:** all but complexity, nesting, arguments, function length and copies. Cognitive complexity has no limit
  from CodeScene.
- **The scale of the score,** so that good and bad repos differ clearly.

## Later

- **Backfill:** running linters on old commits, to get trends from before a repo started.
- **Change coupling:** files that are often changed together though they are in different places. It points at hidden
  dependencies, and comes from git history.
- **Ownership:** who knows a file, and what happens if they leave. Also from git history, but it means storing names.
