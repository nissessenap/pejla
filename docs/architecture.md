# Architecture

What we have decided, how we think the rest will work, and what is open. Why pejla exists: see the
goal in the [README](../README.md#goal).

Each part is marked **decided**, **planned** (our best idea, not tested) or **open**. Only a person moves
something to decided.

## Start here

- **State:** `cmd/pejla/main.go` only prints "not implemented yet". The [Scalafix rule](../scalafix/README.md) for Scala works, but is not published. The
  [skill for agents](../skills/healthy-code/SKILL.md) exists and works with any linter.
- **Next:** [the format](format.md), then step 2 in [the way forward](#the-way-forward). Read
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

The same CLI runs on the laptop and in CI, so with the same linter versions they give the same answer.

## Decided

| What | Choice |
|---|---|
| Rules for Go, Python, TypeScript | Existing linters, with our config |
| Go linter | [revive](https://github.com/mgechev/revive), run directly and not through golangci-lint |
| Rules for Scala | One small Scalafix rule of our own, as we found no linter that covers it well |
| Copied code | An existing tool, jscpd or PMD's CPD |
| CLI, storage, UI | Our own |
| What leaves the repo | Metrics, never code |
| Skill for agents | Ships with pejla. Asks what a refactoring should achieve, and if public functions may change |
| Fail or warn | A setting in the CLI. Turning pejla on must not break everyone's CI |
| Limits | Start from [CodeScene's](reference/counting-rules.md#limits), and adjust as we learn |
| Installing linters | The user does it. pejla uses what is on the machine, and gives an error if a linter it needs is missing |
| Accepting a problem | With the linter's own way, such as `//nolint`. pejla has no rules or exceptions of its own. Agents and people may both do it, with a reason |
| Showing accepted problems | Two modes: with them, or without. The UI gets a filter for it |
| What a change touched | Whole functions. Go's parser says where they start and end |
| New, worse or existing | Not in the first version. Later, by comparing with the numbers that main has stored |
| MCP | After the CLI. Local checks over stdio. Possibly HTTP later, for data about the organisation |

We don't want to maintain linters: every language has its own syntax, and it keeps changing.

What follows from this:

- Linters must run so that accepted problems are still reported. [How, for each linter](reference/linter-output.md#problems-that-someone-accepted).
- Our Scala rule must report through Scalafix, so that `scalafix:off` works on it. The one in our test didn't.
- Two machines can have different linter versions and get different answers. pejla should show the versions, and
  say which ones it is tested with.
- We need good instructions for installing the linters, above all for Scala, which needs Java.

## In one repo: from linters to one list

**Planned.** The CLI runs the linters for the languages it finds, and turns their output into one format.

```mermaid
flowchart LR
  code["Code"] --> go["Go:<br>revive"]
  code --> scala["Scala:<br>Scalafix + our rule"]
  code --> copies["Copied code:<br>jscpd or CPD"]
  go --> format["One format"]
  scala --> format
  copies --> format
  git["git history"] --> hot["Hotspots"]
  format --> hot
  format --> review["review: problems in<br>what you touched"]
  format --> report["report: sent<br>to the server"]
  hot --> report
```

- `pejla review` runs the linters on the current code, and lists every problem in the functions a change touches, and
  [a few more](format.md#what-a-review-shows). `git diff` tells which those are.
- **Later it also says new, worse or existing.** Main stores the numbers for every function on each merge, starting when a repo
  joins. Review then compares with the commit the branch started from, so no old code is linted. Without stored
  numbers for that commit, it only lists the problems. A renamed or moved function will look new.
- Agents work from that list. **The goal decides which mode:**
  - *Adding a feature:* without accepted problems. The target is zero of the others, and pejla says how many were left out.
  - *Refactoring for the best possible code:* with them, as a 10 out of 10 has no exceptions.
- The score is an overview for people.
- **Decided:** a file that can't be parsed, or a linter that fails, is an error and never a pass. A file that a linter skipped is listed.

**The format comes first,** as everything else builds on it. See [the format](format.md).

## From repos to the server

**Planned, not tested.** Each repo's CI sends its own metrics. The server never reads GitHub.

```mermaid
sequenceDiagram
  participant CI as CI on main
  participant API as Server API
  participant DB as Postgres
  CI->>API: Which commit did you store last?
  API-->>CI: abc123
  CI->>CI: Run linters, read git log since abc123
  CI->>API: Metrics for this commit, and which files changed
  API->>API: Check token and format
  API->>DB: Store under repo and commit
```

- **What is sent:** repo, commit and time; the entries above, for every function; for each new commit, which files changed and
  how many lines. No code and no author names.
- **First run:** the server knows no commit, so CI sends the whole git history. GitHub's checkout only gets the last commit unless
  told otherwise, so `pejla report` gives an error when history is missing. Hotspots work from day one. Trends for
  linter problems start that day.
- **Sent twice:** the same commit gives the same rows. A repo that rewrites main is imported again.
- **Access:** each repo can only write its own data. Unknown fields are rejected, so code can't slip in. The one free text is the
  reason for accepting a problem, so people shouldn't write anything secret there. A newer format than the
  server knows gets a clear error.
- **How repos start:** a GitHub Action for the organisation, which each repo adds to its workflow. Rules for a whole
  organisation can't do it, as GitHub's required workflows don't run on push to main.

From this, the database can answer how a repo changes over time, and which files are both complex and often changed.

## Score

**Planned, and part of the work to find out.** The idea so far:

- One score from 1 to 10 for each category, such as complexity, nesting and length. The total comes from those.
- It depends on how many functions there are. In our test, just adding up the problems gave every large repo about 1.
- The aim: fixing any problem raises the score, and 10 means no problems. That works for one file, but is not solved for a repo.
- It is for people. We tested if it finds files that later get bug fixes, and file size did that better.

The formula for one file, examples, and numbers for five repos are in [hotspots and score](reference/hotspots-and-score.md).

## UI

**Planned.** Its job is to show where to focus, going down one level at a time:

1. **Organisation:** which repos are worst, and which are getting worse?
2. **Repo:** a map of hotspots, and the trend.
3. **File and function:** the problems, as an agent would see them.

## The way forward

| Step | Done when |
|---|---|
| 1. [The format](format.md), with a JSON example for each kind of problem | [Saved output](reference/linter-output.md) from all four languages fits, and every problem can be tied to a function or a file |
| 2. CLI for Go and Scala, with the skill and install instructions | Used for daily feature work and one large refactoring |
| 3. Server and `pejla report` | A few repos send data on every merge |
| 4. UI | Someone uses it to choose what to fix |
| 5. Python and TypeScript | Same as step 2 |

Step 3 can start while step 2 is in use, as trends need time to build up.

## Open

- **Does the score count accepted problems?** Suggestion: yes, so that 10 means no exceptions. The UI can also show it without them.
- **Nesting in Go:** revive counts each `else if` as one level deeper, so a long flat chain looks deep. Suggestion: accept it at first, and
  propose a setting to revive if it's in the way.
- **jscpd or CPD?** Suggestion: jscpd, as it also finds near copies. We installed it with npm. CPD needs Java.
- **What is the default, fail or warn?** Suggestion: warn.
- **How do users get our Scala rule?** Scalafix can load one from a published package.
- **Whose linter config runs?** A repo often has its own, with other limits and rules turned off. Ours gives numbers that
  can be compared between repos. Suggestion: ours, next to the repo's own.
- **Problems right at the limit:** is complexity 9 a problem, or only 10? CodeScene and our tests say 9.
- **Limits we have not tested with agents:** all but complexity, nesting, arguments, function length and copies. Cognitive complexity has no limit
  from CodeScene.
- **The scale of the score,** so that good and bad repos differ clearly.

## Later

- **Backfill:** running linters on old commits, to get trends from before a repo started.
- **Change coupling:** files that are often changed together though they are in different places. It points at hidden
  dependencies, and comes from git history.
- **Ownership:** who knows a file, and what happens if they leave. Also from git history, but it means storing names.
