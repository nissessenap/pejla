# The server, first version

How `pejla report` and `pejla serve` work. The first version answers one question: **where should an
organisation focus?** The [architecture](architecture.md#from-repos-to-the-server) has the whole plan.

**Everything here is planned, not decided,** unless it says so. A **guess** is something we have not tested and expect to change.

```mermaid
flowchart LR
  ci["CI on main:<br>pejla report"] -- "PUT /api/v1/report<br>the repo's token" --> server["pejla serve"]
  server --> db[("Postgres")]
  person["Person or script"] -- "GET /api/v1/focus<br>read token" --> server
```

## What the CLI sends

One JSON document for each commit on main, compressed with gzip:

```json
{
  "commit": "2182cfd0c5b0ad5a3c0f1f0c7f3b1f0f9a1d2e3f",
  "time": "2026-12-27T20:43:51Z",
  "report": {"format": 1, "linters": [], "functions": [], "problems": [], "skipped": []},
  "churn": [{"file": "server.go", "commits": 34}]
}
```

- **`report`** is [the format](format.md), for every function in the repo. It is measured on the commit, not on the files on disk.
- **`time`** is when the commit was made, from git.
- **`churn`** is how many commits on main touched a file in the year before this one, following renames. Only for files in `report`, so no other file names are sent.
- **No code, no author names and no commit messages.** The repo's name isn't sent either, as the token says which repo it is.

**Changed from the earlier plan:** CI counts the commits itself. The plan was to send which files each commit changed, and let the server count. That needs a way to
ask for the last commit, rules for a rewritten main, and rules for two runs that finish in the wrong order. git keeps the history anyway, so we can send more of
it the day something needs it, such as files that change together.

`pejla report` gives an error and sends nothing when:

- the clone is shallow, as the counts would be too low. In GitHub's checkout, set `fetch-depth: 0`
- there is no Go code. That is all pejla measures so far, and an empty report would look healthy
- a file can't be parsed, or git fails
- the server doesn't answer with success

`pejla report --dry-run` writes the document instead of sending it, so that anyone can see what leaves the repo.

## Tokens

| Token | Can | Where it comes from |
|---|---|---|
| One for each repo | Write that repo's reports, and read nothing | `pejla token owner/repo`, run where the database can be reached. Run it again to replace the token |
| One for reading | Read everything, and write nothing | `PEJLA_READ_TOKEN`, set for the server. It doesn't start without one |

- The database has only a SHA-256 of a repo's token. The token is random, so that is enough.
- The CLI reads `PEJLA_SERVER` and `PEJLA_TOKEN`. It sends the token only over HTTPS, or to the same machine, and never follows a redirect.
- **Open: tokens, or GitHub's own identity (OIDC)?** With [OIDC](https://docs.github.com/en/actions/reference/security/oidc), GitHub signs a short-lived token that names the repo, so nobody
  has to store a secret in each repo. But it works only from GitHub Actions, and the server must fetch GitHub's public keys. Suggestion: tokens first, as they work in every CI and on a laptop.
  OIDC can be added next to them, but each repo's workflow then has to change.

## What is stored

| Table | Has | For |
|---|---|---|
| `repos` | Name, token hash, and which report is the latest | Access |
| `reports` | One row for each repo and commit: the whole report as `jsonb`, and a few totals | Trends, and later comparing a review with main |
| `files` | One row for each file in the latest report: churn, complexity and number of problems | Focus |

- **The whole report is kept,** so `files`, and later the score, can be worked out again when we change our minds.
- **Nothing is deleted.** A guess: see [the sizes](#tested).
- **Sent twice:** the later one replaces the first.
- **The latest report** is the one with the newest commit, not the one that came last. So it doesn't matter if CI finishes in the wrong order. A commit from the future is refused, as it would stay the latest.
- One server is for one organisation. A guess: nothing keeps teams from seeing each other's repos.

## The API

| | Token | Answer |
|---|---|---|
| `PUT /api/v1/report` | The repo's | 204 |
| `GET /api/v1/focus` | For reading | Repos and files, worst first. `?repo=owner/name` for one repo, and `?limit=` for the number of files, 20 if left out |

```json
{
  "repos": [
    {"repo": "owner/name", "commit": "2182cfd…", "time": "2026-12-27T20:43:51Z",
     "functions": 270, "unhealthy": 27, "problems": 31, "accepted": 2}
  ],
  "files": [
    {"repo": "owner/name", "file": "server.go", "commits": 34, "complexity": 410, "hotspot": 13940, "problems": 7, "accepted": 1}
  ]
}
```

- **Files** are sorted by `hotspot`: commits times the complexity of all functions in the file, as in [our test](reference/hotspots-and-score.md). Only files with a problem that
  nobody accepted are listed, as the others have nothing to fix.
- **Repos** are sorted by the share of functions with such a problem (`unhealthy` of `functions`). A guess, until there is a score.
- Errors are `{"error": "…"}`: 400 for a report that breaks the format, 401 for a wrong token, 404 for an unknown repo and 413 for one that is too large.

The server checks everything in a report: unknown fields, rules and reasons for skipping are refused, so that code can't slip in by mistake. A newer format than the server knows gives "update the server".
The names of functions, files and types can be anything, and so can the reason for accepting a problem.

## Not in the first version

- **The score.** The formula for a repo [isn't solved](reference/hotspots-and-score.md#the-score-for-a-whole-repo).
- **The UI,** and logging in as a person.
- **Trends in the API.** They are stored from the first day.
- **Showing accepted problems** in the list of files. They are only counted.
- **New, worse or existing** in a review. The numbers it needs are stored.
- **The GitHub Action** that repos add, and a container image.
- **HTTPS in the server.** Put it behind a proxy that has it.
- **Changing the tables** of a server in use. The first change to them needs a way to do that.

## Tested

Nothing yet.
