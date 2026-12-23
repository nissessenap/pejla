# Architecture

What we have decided, how we think the rest will work, and what is open. Why pejla exists: see the
goal in the [README](../README.md#goal).

Nothing here is built yet. Each part is marked **decided**, **planned** (our best idea, not tested) or
**open**. What we have tested so far is in [reference](reference/README.md).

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

The same CLI runs on the laptop and in CI, so an agent and a pull request get the same answer.

## Decided

| What | Choice |
|---|---|
| Rules for Go, Python, TypeScript | Existing linters, with our config and pinned versions |
| Rules for Scala | One small Scalafix rule of our own, as no linter covers it well |
| Copied code | An existing tool, jscpd or PMD's CPD |
| CLI, storage, UI | Our own |
| What leaves the repo | Metrics, never code |
| Skill for agents | Ships with pejla. Asks what a refactoring should achieve, and if public functions may change |

We don't want to maintain linters: every language has its own syntax, and it keeps changing.

## In one repo: from linters to one list

**Planned.** The CLI runs the linters for the languages it finds, and turns their output into one format.

```mermaid
flowchart LR
  code["Code"] --> go["Go:<br>golangci-lint"]
  code --> scala["Scala:<br>Scalafix + our rule"]
  code --> copies["Copied code:<br>jscpd or CPD"]
  go --> format["One format"]
  scala --> format
  copies --> format
  git["git history"] --> hot["Hotspots"]
  format --> hot
  format --> review["review: new, worse<br>or existing"]
  format --> report["report: sent<br>to the server"]
  hot --> report
```

- `pejla review` runs the linters on the base and on the current code. It lists every problem in the
  functions a change touches, as new, worse or existing.
- Agents work from that list, and the target is zero. The score is an overview for people.
- A file that can't be parsed, or a linter that fails, is an error and never a pass.
- The config comes from pejla, so a repo can't quietly turn a rule off. A repo can change limits in a file
  that people edit.

**The format is the hardest part, and comes first.** To say "worse", each entry needs at least:

| Field | Example | Difficulty |
|---|---|---|
| File and function | `server.go`, `(*Server).Start` | Many linters only give a line |
| Rule | `complexity` | Every linter has its own names |
| Value and limit | 23, 9 | Often only inside a text, and only when over the limit |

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

- **What is sent:** repo, commit and time; the entries above; for each new commit, which files changed and
  how many lines. No code and no author names.
- **First run:** the server knows no commit, so CI sends the whole git history. Problems from before that
  day are unknown until we decide on a backfill.
- **Sent twice:** the same commit gives the same rows. A repo that rewrites main is imported again.
- **Access:** each repo can only write its own data. Unknown fields are rejected, so code can't slip in.

From this, the database can answer how a repo changes over time, and which files are both complex and often changed.

## UI

**Planned.** Its job is to show where to focus, going down one level at a time:

1. **Organisation:** which repos are worst, and which are getting worse?
2. **Repo:** a map of hotspots, and the trend.
3. **File and function:** the problems, as an agent would see them.

## The way forward

| Step | Done when |
|---|---|
| 1. The format | Real output from Go and Scala tools fits, and Python and TypeScript are checked on paper |
| 2. CLI for Go and Scala, with the skill | Used for daily feature work and one large refactoring |
| 3. Server and `pejla report` | A few repos send data on every merge |
| 4. UI | Someone uses it to choose what to fix |
| 5. Python and TypeScript | Same as step 2 |

Step 3 can start while step 2 is in use, as trends need time to build up.

## Open

- Does a pull request fail on new problems from day one, or only warn?
- Which limits? Is a long file a problem in itself? Does cognitive complexity get one?
- How do the linters get installed, on a laptop and in CI? Scala needs Java.
- How can a person accept a problem that isn't worth fixing?
- How do we score a repo, and then an organisation?
- How do hundreds of repos start sending data? GitHub's org-wide required workflows don't run on push to main.
- Backfill: do we run linters on old commits to get a trend from day one?
- Change coupling, ownership and an MCP server: when, if at all?
