# The server

A design for `pejla report` and `pejla serve`. They should answer one question: **where should an organisation focus?**
The [architecture](architecture.md#from-repos-to-the-server) has the whole plan.

**Decided:** repos prove who they are with [GitHub OIDC](#how-a-repo-proves-who-it-is), metrics leave the repo but code never does, and the six choices under [Decisions](#decisions). **Everything else here is planned.** A **guess** is
something we haven't tested. **State:** all of the first version is built, but not tried with real tokens and logins from GitHub.

We built a throwaway version first, with tokens instead of OIDC, and ran it on cobra, caddy and prometheus. [What it taught us](#what-the-first-try-taught-us) is at the end.

## The picture

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/server-dark.svg">
  <img src="images/server-light.svg" width="480" alt="A report goes from the repo's CI, past the login proxy, to pejla serve, which saves it in Postgres. Your browser reaches pejla serve through the login proxy.">
</picture>

1. **GitHub gives the job a signed token.** It says "this is repo X, on main".
2. **`pejla report` sends the numbers and the token.** The login proxy is [oauth2-proxy](#how-people-log-in), a ready-made program. It lets reports pass without a login, as no person is there to log in. pejla checks the token instead.
3. **pejla gets GitHub's public keys,** to check that GitHub really signed the token. So nobody can send numbers for a repo that isn't theirs. The keys are public, and pejla keeps them, so it doesn't ask for each report.
4. **pejla saves the report in Postgres.**
5. **You open the page in your browser.** The login proxy sends you to GitHub to log in, and lets you through to pejla if you belong to the organisation. pejla stores nothing about you.

## Decisions

**Decided on 2026-12-28.** The other options are kept, to show what was turned down.

| # | Question | Options | Decided |
|---|---|---|---|
| 1 | Which repos may send? | **A.** Every repo in the GitHub organisations that the server lists. **B.** Each repo must be added by hand | **A.** A repo joins by adding a workflow. With B someone has to run a command for each, and a repo that nobody added is easy to miss. But with A, anyone who can create a repo in the organisation can add one to the list |
| 2 | How do people log in to read? | **A.** One shared password. **B.** [oauth2-proxy](https://github.com/oauth2-proxy/oauth2-proxy), a ready-made program, in front of pejla. People log in with GitHub. **C.** GitHub login built into pejla | **B.** We don't build a proxy of our own. C is planned for later. B needs no login code in pejla, but [everyone who gets in sees all repos](#how-people-log-in). With C, people see the repos that they can see on GitHub. We don't share passwords, so not A |
| 3 | What shows the answer? | **A.** A simple page from the server. **B.** Only the API, and the page later | **A.** Nobody chooses what to fix from JSON, so with B we don't learn if the answer is any good. It moves the first part of the UI from step 4 to step 3 |
| 4 | Which code comes first? | **A.** Bad code that changes often. **B.** The repo with the lowest score | **A.** It says where bad code costs the most now. Large, busy repos come first. The score is shown next to it |
| 5 | Do accepted problems lower the score? | **A.** Yes. **B.** No | **A.** 10 then means no exceptions. The lists of what to fix leave them out |
| 6 | May we change the rule in [CLAUDE.md](../CLAUDE.md) about network calls? It only allowed the user's own server and the update check | **A.** Yes, to also allow [two calls to GitHub](#how-a-repo-proves-who-it-is) for OIDC. **B.** No | **A.** OIDC doesn't work without them |

3 to 5 can be changed later without losing data.

These are planned:

- **Tests are left out** of the score and the lists, as in our [hotspot test](reference/hotspots-and-score.md). They are stored. 40% of the problems in prometheus are in tests.
- **Nothing is deleted.** See [the sizes](#storage).
- **A report that can't be sent fails its job,** as an error always does. It runs in a job of its own after the merge, so it stops nothing else.

## What the CLI sends, and when

`pejla report` runs on every push to main, in a job of its own. It sends one JSON document, compressed with gzip:

```json
{
  "commit": "2182cfd0c5b0ad5a3c0f1f0c7f3b1f0f9a1d2e3f",
  "time": "2026-12-27T20:43:51Z",
  "report": {"format": 7, "linters": [], "limits": [], "functions": [], "problems": [], "skipped": []},
  "churn": [{"file": "server.go", "commits": {"2026-11": 9, "2026-12": 4}}],
  "people": [{"file": "server.go", "commits": {"Ada Lovelace": 11, "Bo Ek": 3}}],
  "together": [{"files": ["client.go", "server.go"], "commits": 6}]
}
```

- **`report`** is [the format](format.md), for every function in the repo. It is measured on the commit, not on the files on disk.
- **`commits`** for a function in `report` is how many commits on main changed any of its lines, in the same months as `churn`. pejla follows the lines back through each commit, also when the file is renamed. A comment above the function doesn't count, and code that was moved is new where it is now.
  When a commit replaced the first or last lines, it is a guess where the function was before. Of 180 functions in gitlab-org/cli and gitlab-runner, 169 had the same count as `git log -L`, and the rest a lower one, by at most 2. All 10,370 functions in the first took about a second.
- **`time`** is the commit's committer date.
- **`churn`** is how many commits on main touched a file, for each of the last 12 months. A merged branch counts once, and a renamed file keeps its count, unless one commit moved and edited more than 10,000 files. It has only files that are in `report`.
  Months are in UTC. A commit dated in the future counts for this month.
  The server adds up this month and the 11 before it, counted from today. So the numbers go down over time in a repo that nobody touches.
- **`people`** is who made the commits to each file in the same months, by the author's name in git. It has no email addresses, and doesn't say when. If someone's name in git is an address, only what is before the @ is sent, and the server refuses names with an address in them. Email addresses are only used in CI, to see that two names are one person.
  Each commit inside a merged branch counts, as the one who merges may not have written it. Names that end with `[bot]` are left out. A repo can correct its names with git's [`.mailmap`](https://git-scm.com/docs/gitmailmap).
- **`together`** is how many commits on main touched both files, in the same months as `churn`. A merged branch counts as one commit. It has at most 1,000 pairs, those with the most commits, and at least 3 commits for each.
  Tests are left out, as they should change with their code. So are commits that touch more than 30 of the other files, as those say nothing about which belong together.
- `format` covers the whole document. A server takes only the one that it knows, so **update the server and the CLI together**. While pejla is alpha, no code is kept for older ones: delete the database if its reports are from before a change of the format.

**Changed from the earlier plan:** CI counts the commits, and the history isn't sent. Before, it would send which files each commit changed, and how many lines, and the server would count. That needs a way to ask for the last commit, and an import
again when main is rewritten. git keeps the history, so we can send more of it the day something needs it.

`pejla report` sends nothing, and gives an error, when:

- the clone is shallow, as the counts would be too low. In GitHub's checkout, set `fetch-depth: 0`
- the clone is partial, as from `filter: blob:none` in GitHub's checkout, as old versions of the files are needed
- there is no code in a language that pejla measures, as an empty report would look healthy
- a file can't be parsed, or git fails. So one such file keeps the whole repo's numbers old until it is fixed
- it doesn't run in GitHub Actions with `id-token: write`
- `PEJLA_SERVER` is missing, or doesn't start with `https://`

If the server doesn't answer, or refuses the report, that is an error too. If there is no answer, or one that says that the server has a problem, it tries again up to three times, for at most 5 minutes. The next push sends everything again, so a lost report only leaves a gap in the trend.

`pejla report --dry-run` writes the document and sends nothing. It works everywhere, so anyone can see what would leave the repo.

```yaml
on:
  push:
    branches: [main]
permissions:
  contents: read
  id-token: write # lets the job ask GitHub for a token that says which repo it is
jobs:
  report:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7 # use the full commit hash, as all code in this job can ask for a token
        with: {fetch-depth: 0}
      # install pejla, as in docs/guide.md#in-ci
      - run: pejla report
        env:
          PEJLA_SERVER: ${{ vars.PEJLA_SERVER }} # not a secret, so set it once for the organisation
```

## How a repo proves who it is

GitHub signs a short-lived token for the job, which says what repo and branch it runs for ([GitHub's reference](https://docs.github.com/en/actions/reference/security/oidc)). The CLI asks for one just before it sends, with
the server's address as audience. No secrets are stored in the repos.

The server checks, and refuses the report if any of them is wrong:

| In the token | Must be | Why |
|---|---|---|
| Signature and `iss` | GitHub's | Nobody else can make one |
| `aud` | The server's own address | A token meant for another service doesn't work here |
| `exp`, `nbf` | Valid now | |
| `repository_owner_id` | In the server's list | Anyone on GitHub can get a token. The ID and not the name, as a name can be taken over |
| `ref` | `refs/heads/main`. The server has a setting for another name, and for single repos, by ID | A branch can't replace the numbers for main. The token doesn't say which branch is the default. Allowing both `main` and `master` for every repo is unsafe, as anyone who can push could create the other one |
| `event_name` | `push` or `workflow_dispatch` | Others, such as `pull_request_target`, can also have main as `ref` |
| `sha` | The commit in the report | The numbers are for the commit that was pushed. A guess: GitHub shows this field but doesn't describe it |

- **`repository_id` is the repo,** so it keeps its history when it is renamed. The name is stored for showing it, and updated with each report.
- **The first report adds the repo.** Nothing else is needed.
- **`run_id` decides which report is the latest,** and then `run_attempt`. So it doesn't matter if CI finishes in the wrong order, or if main is rewritten. Commit dates can't be trusted for that. A guess:
  GitHub doesn't promise that the number grows, but it did in the 200 runs of two repos that we looked at.
- **A repo that moves to another organisation** can't send any more, unless that one is in the list too. Its old numbers stay until someone removes it.
- Other fields, such as `actor`, are not stored. That one names a person.

**What this doesn't stop:**

- Someone who can push to main can send false numbers for that repo, but not for another.
- So can any action or program in a job on main with `id-token: write`. That is why the report has its own job.
- A stolen token works until it expires, after 5 minutes in GitHub's example. It can only send a report for the same commit.

**Laptops** can't send to a real server. That is what we want, as it is for main. `--dry-run` works there, and so does [a server on the laptop itself](#trying-it-on-one-computer).

**Other CI** can't send in the first version. GitLab has the same kind of token but with other fields, so it can be added as a second issuer. GitHub Enterprise Server has its own issuer, which would be a setting. Not checked.

**Two calls to GitHub are new,** see [decision 6](#decisions): the CLI asks for the token, and the server gets GitHub's public keys.
We'd use [go-oidc](https://github.com/coreos/go-oidc) to check tokens, and not write that ourselves.

**Tried on 2026-12-28 with the real GitHub,** with pejla at commit `92428a2`, on a laptop behind [ngrok](#trying-it-with-the-real-github). A run started by a push to main was stored, and so was one started by hand. The same job run again replaced its own report.
A run on another branch got 403, and so did an owner that isn't in the list. A made-up token got 401.

## How people log in

There is no shared password, and we don't write a proxy ourselves.

**First version: oauth2-proxy, decided.** [oauth2-proxy](https://github.com/oauth2-proxy/oauth2-proxy) is a ready-made open source program that runs in front of pejla. People log in with their own GitHub account, and must be a member of the organisation. It has [GitHub login and a check of the organisation](https://oauth2-proxy.github.io/oauth2-proxy/configuration/providers/github). Any proxy that does the same works, also with the company's own login.

- **Everyone who gets in sees all repos.** Until pejla has its own login, don't connect a repo that is secret inside the company.
- **Only two addresses pass without a login:** `PUT /api/v1/report`, which has its own token, and `GET /healthz`. List those two and nothing else, so that a new page is behind the login from the start.
- **The proxy must be the only way in.** pejla can't tell who is asking, so anyone who reaches it directly can read everything. `pejla serve` therefore listens only on `127.0.0.1` unless a setting says otherwise.
  If the proxy runs somewhere else, the network must stop everyone but the proxy.
- **Don't turn on the proxy's `--reverse-proxy` setting,** which is common with a load balancer in front. The proxy then believes a header that says which page is asked for, so anyone can skip the login. We tried it, and it's true.
  If you must have it, set `--trusted-proxy-ip` and let the load balancer remove `X-Forwarded-Uri` from what comes in.
- **Someone who leaves the organisation gets in until their login expires.** The proxy checks membership only at login, and a login lasts 7 days unless you change it. Set it to 12 hours.
- **More than one organisation:** the proxy takes one, or a list of teams from several.

```sh
oauth2-proxy --provider=github --github-org=acme --email-domain='*' \
  --cookie-expire=12h --pass-user-headers=false --pass-basic-auth=false \
  --upstream=http://127.0.0.1:8080 --redirect-url=https://pejla.example.com/oauth2/callback \
  --skip-auth-route='PUT=^/api/v1/report$' --skip-auth-route='GET=^/healthz$'
```

This listens on `127.0.0.1:4180` without HTTPS. So it also needs `--http-address` for others to reach it, and a certificate, or a load balancer in front that has one. With a load balancer, the network must let only that one in. `--github-org` must be written exactly as on GitHub. `--email-domain='*'` is there because the organisation decides who gets in, and not the email address.

It also needs a client ID and a client secret from an OAuth app on GitHub, and a random secret for its cookies. Let the organisation own the app, as GitHub can
[block apps that others own](https://docs.github.com/en/organizations/managing-oauth-access-to-your-organizations-data/about-oauth-app-access-restrictions) until an owner approves them.

**Tried on 2026-12-28** with oauth2-proxy 7.15.6, but with stand-ins for GitHub and pejla. A member got in and someone else didn't, though they saw a plain error 500. A report of 60 MB passed with its token, and everything else we tried
without a login was sent to log in. **Not tried:** the real GitHub, and organisations with single sign-on (SAML).

**Later, planned: login in pejla,** where you see a repo only if you can see it on GitHub. pejla would ask GitHub which repos you can read, and compare with the `repository_id` it already stores, so no reports need to be sent again.
A guess: a GitHub App that may only read metadata is enough. pejla would then call GitHub for more than in [decision 6](#decisions), so that rule needs another look then.

## Storage

| Table | One row for | Has |
|---|---|---|
| `repos` | Each repo | GitHub's ID, and the name. If two have the same name, the one that sent last has it. Also the number of functions and the [cost](#the-score) for each category, and the limits, from the latest report |
| `reports` | Each repo and commit | `run_id` and `run_attempt`, time, and the whole document as `jsonb`. Also the number of functions, the cost for each category, the versions of the linters, and the limits, for [the trend](#the-trend) |
| `people` | Each person and file in a repo's latest report | The name, and the number of commits |
| `files` | Each file with something to fix in a repo's latest report, without tests | The cost of the problems that nobody accepted, and commits for each month. A copy is in [one of its files](#how-the-answer-is-shown) |

- **The whole document is kept, but without names of people.** The rest can be worked out from it again, so the score can change without asking every repo to send again. The server does that by itself when it starts with a new formula, and answers when it is done. A later `pejla review` that says new, worse or existing needs the functions too.
- **`repos` and `files` only have the latest,** so the first page is fast however long the history gets. The page for a repo comes from its latest report.
- **The same commit again** replaces the first one, as a newer pejla can measure something else. A run with a lower `run_id` or `run_attempt` never replaces a higher one.
- **One report is stored completely or not at all,** and one at a time for each repo.
- **Nothing is deleted.** Prometheus, with 10,000 functions, takes 0.6 MB for each report, or 3 GB in a year with 20 merges every working day. Most repos are much smaller. Cleaning up is easy to add, but
  what is deleted is gone.
- **Changes to the tables** are numbered SQL files, which the server runs when it starts.

## The API

| | Who | Answer |
|---|---|---|
| `PUT /api/v1/report` | A repo, with its token from GitHub | 204 |
| `GET /`, `GET /repos/{id}` and `GET /repos/{id}/file?path=…` | People, after [the login proxy](#how-people-log-in) | [The pages](#how-the-answer-is-shown) |
| `GET /style.css`, `GET /sora.woff2` | The same | How the pages look, and the font of the headings |
| `GET /healthz` | Anyone | 200 if the database answers |

Errors in `/api` are `{"error": "…"}`: 400 for a report that breaks the format, 401 for a bad token, 403 for a repo, branch or event that isn't allowed, 503 if GitHub's keys can't be fetched, and 413 for a report over 64 MB, also when it is that large only after gzip is undone. More than a million functions, problems and files together is a 400.
The token is checked before the report is read.

**The server checks the whole document.** Unknown fields, rules and reasons for skipping a file are refused, so that code isn't sent by mistake. A report with a [`broken`](format.md) file is refused too, as it isn't complete. If a place names a function, that one must be in the list. Names, and the reasons for accepting, can be any text.

With `--local` there is also `/mcp`, for [coding agents](#asking-from-a-coding-agent). There is no other JSON for reading.

## The score

The formula is the one for [a file](reference/hotspots-and-score.md#the-score-for-one-file), for each 100 functions. Every problem costs a little for being there, and more the further it is over the limit:

```
cost             = 0.25 + (value - limit) / limit
P                = 100 x costs / number of functions
score            = 1 + 9 / (1 + P / 10)    for one category, with its own costs
score, the total = 1 + 9 / (1 + P / 20)    with the costs of all categories
```

**What counts:** all code except tests, also accepted problems ([decision 5](#decisions)). A test is a file ending in `_test.go` in Go. For Scala it is a file under `src/test`, and for Python one in a folder called `test` or `tests`, or called `test_*.py`, `*_test.py` or `conftest.py`. For TypeScript it is one ending in `.test`, `.spec` or `.cy` before `.ts`, or in a folder called `__tests__`. Those are guesses. A copy, or a group of similar functions, costs
once, in the first of its files that isn't a test. A repo without functions gets no score, and neither does a category that pejla doesn't measure in that language, such as file length in Scala.

The numbers from 2026-12-27, before pejla could find copies. With those, on 2026-12-28, the totals were 5.4, 4.5 and 3.9, and the categories the same. Both are also from before the limit for long conditions went from 2 to 3, which
puts that category at 9.2, 9.2 and 8.7, and raises the totals:

| Repo | Total | Complexity | Nesting | Arguments | Length | Conditional | File length |
|---|---|---|---|---|---|---|---|
| cobra | 5.5 | 6.0 | 9.0 | 10 | 6.0 | 8.1 | 9.5 |
| prometheus | 4.8 | 4.4 | 9.1 | 8.2 | 7.1 | 8.1 | 9.4 |
| caddy | 4.0 | 3.6 | 8.3 | 9.4 | 6.4 | 7.0 | 9.6 |

- **A fix raises the total** if the function stays or is split, and 10 means no problems. An average of the categories does that too, but put all three between 7.4 and 8.1.
- **Size doesn't matter by itself.** But adding healthy functions raises the score, and deleting them lowers it. Deleting a function with one small problem can lower it too.
- **10 and 20 are guesses,** chosen so that these three differ. The [earlier try](reference/hotspots-and-score.md#the-score-for-a-whole-repo) used 4, which put complexity between 2.3 and 4.0. We need to try it on
  repos that people agree are bad.
- **It is an overview, and not a target for one change.** It has not been shown to predict anything, and file size [did better](reference/hotspots-and-score.md) at finding files that later get fixes.

## How the answer is shown

One page for each level, made on the server without JavaScript. They are always dark, and get nothing from other sites. This is what the first page says, with real numbers:

> | Repo | Score | Worst category | Start with | Measured commit |
> |---|---|---|---|---|
> | prometheus/prometheus | 4.5 | Complexity 4.4 | promql/engine.go, cmd/prometheus/main.go, promql/functions.go | 2026-12-27 |
> | caddyserver/caddy | 3.9 | Complexity 3.6 | modules/caddyhttp/reverseproxy/reverseproxy.go, modules/caddyhttp/matchers.go, caddyconfig/httpcaddyfile/httptype.go | 2026-12-24 |
> | spf13/cobra | 5.4 | Complexity 6.0 | completions.go | 2026-12-19 |

- **The order** is the same everywhere: the cost of a file's problems times its commits in the last year. For a repo, all its files are added up. Accepted problems are left out, and files that nobody changed get 0.
  A copy counts here for the file among its places that changed most and isn't a test, so that it isn't hidden by one that nobody touches. For the first page that file is chosen when the report comes in.
  A guess: our hotspot test used the complexity of the whole file, and not only of its problems.
- **Organisation:** the repos, each with the three files to start with. One list of files for all repos doesn't work: prometheus takes 15 of the first 20 places.
- **Repo:** its files with something to fix, with commits and number of problems that nobody accepted, and the problem that is furthest over its limit, so that people see why. The first 5 are next to the map. Each opens to show its functions and problems, as an agent would see them from `pejla review --all`, with links to the code on GitHub. The server doesn't go there itself.
- **Own limits:** a repo that has [changed its limits](guide.md#change-the-limits) says so on both pages, with its own values and pejla's, as higher limits give a better score. The score is still counted with the repo's own limits.
- **[The map](#the-map)** on a repo's page shows where its code changes.
- **[The trend](#the-trend)** of the score is on both pages.
- **[Five graphs](#the-graphs)** on a repo's page show how it is going.
- **Old numbers** are marked when the commit is more than 30 days old, which is a guess. A repo that stopped sending must not look fine.

### The map

Each file is a circle, inside the circles of its folders, as on CodeScene's map of hotspots. A click on a folder shows only that one, and a click on a file goes to [its own page](#one-file).

- **The area is the number of lines,** up to the end of the last function or problem, as the report doesn't have the length of a file.
- **The colour is the number of commits** in the last 12 months, or, with a link above the map, the number of problems that nobody accepted. The steps are the same for all repos, so that maps can be compared:
  12 commits is one a month, and 52 is one a week. They are guesses.
- **The numbers 1 to 5** are the first files in the list of what to fix, if anyone changes them.
- **Tests are left out,** and so are files without functions or problems, as the report doesn't have them.
- **People** is a third choice. The strongest colour is then for files that only one person changed.
- **A copy counts as a problem in all of its files,** but the list of what to fix has it only once.
- **At most 1,000 files are shown:** the numbered ones, and those with the most commits or problems. A folder shows its own 1,000, and the page links to the folders that have more. It also says how many files directly in a folder there is no room for.
- **The server works out where the circles go** each time. The page needs no JavaScript for it, and has the same numbers in a table.

**All repos** are on a map like it on the first page, when at least two have a score. The area is the number of functions, and a stronger colour is a lower score. Repos of the same owner are together.

### One file

Each file has a page, with its problems, lines, commits and the trend of its score. The accepted problems are there too, as they count in the score.

- **The score** is [the one for a file](reference/hotspots-and-score.md#the-score-for-one-file): `1 + 9 / (1 + costs / 4)`. The size of the file doesn't matter, so it can't be compared with a repo's score.
- **The trend** follows the same rules as [that of a repo](#the-trend), but starts with the first report that has the file, and has at most 60 commits, as the server reads the whole report for each. With 37 reports of 10,000 functions the page took about half a second.
- **Which functions change most** shows at most 5 of them, with how many [commits](#what-the-cli-sends-and-when) changed each. The strong colour is for those with problems that nobody accepted.
- **Who has changed it** is a list of names and commits. It counts commits and not lines, and only from the last 12 months. So someone who knows a file well, but wrote it earlier, isn't there.
- **In the trend, a renamed file starts over,** as reports don't say what it was called before.

### The trend

Both pages show how the total score has changed in the last 12 months: a small line for each repo on the first page, and a larger picture on the repo's own page. There the shape is the number of functions, and the score is written in it, as a repo can grow a lot while its score stands still. That page also says how much each category has changed, and has all the numbers in a table.

- **It needs scores for two commits,** and one of them must be the latest. Until then the pages say so.
- **It starts with the first report,** or with the oldest one from this month and the 11 before it. The changes are since that commit.
- **It goes by the commits' dates,** and not by when the reports came. A commit with a later date than that of the latest report is left out, as main has been rewritten since. A date in the future counts as now.
- **The scale of a line fits the scores,** but always covers at least two steps. So a line that falls a lot on one page can be a smaller change than one on another. Read the numbers next to it.
- **With many reports, only some are shown:** at most 200 for a repo, and 60 on the first page. They are the first one, and then the last ones from equal parts of the time.
- **Another version of pejla or a linter can give other numbers** for the same code. The repo's page says so if the first and the last report have different versions. It also says if the limits were not the same, in a language that both have. Formulas don't matter, as all scores come from the newest.

With 50 repos that have 5,000 reports each, getting the numbers for the first page took 0.6 seconds, and for one repo 0.02.

### The graphs

They are on a repo's page, below the map.

- **Problems that came and went** compares the last report of each month with the last one before it. The first report is what the first month is compared with.
  - A problem is the same if it has the same rule in the same function. It can have got better or worse. A function or file that gets a new name counts as both new and gone.
  - A problem that comes and goes within a month isn't seen. A month without a report has no bars, and the next one has its changes.
  - Accepted problems count, as they do in the score, and tests don't. A new version of pejla, or other limits, can find other problems, which then look new.
- **Bad and busy files** has each file by its [score](#one-file) and its commits in 12 months. The marked corner is for a score below 4 and at least 26 commits, or one every other week. Those are guesses. At most 1,000 other files are shown, and those that change least are left out.
- **How much of the work is in bad files** compares how many files have a low score with how many of the changes they get. A commit counts once for each file in it.
- **The score in each category** has one line for each, all with the same scale. A category that wasn't measured in the first report has no line.
- **Files that change together** joins the names of two files with a line. The pairs with the most commits come first, until there are 10 names.
  - A pair is shown if at least 5 commits touched both, and those are at least 30% of the commits to the one that changed least. From 50% it has a strong colour. The limits are guesses.

## Running it

- **Three parts:** `pejla serve`, a Postgres database, and [oauth2-proxy](#how-people-log-in) in front.
- **Settings** come from the environment, and `pejla serve --help` lists them too. The server doesn't start if one of the first three is missing. The proxy has its own settings, and pejla never sees its secrets.

  | | |
  |---|---|
  | `PEJLA_DATABASE_URL` | Postgres, such as `postgres://pejla:password@localhost/pejla`. The user must be allowed to create tables |
  | `PEJLA_ADDRESS` | The server's own address, such as `https://pejla.example.com`. The repos must have the same in `PEJLA_SERVER` |
  | `PEJLA_OWNERS` | The IDs of the GitHub organisations whose repos may send, with a comma between. `gh api users/NAME --jq .id` gives the ID, also for a personal account |
  | `PEJLA_BRANCH` | The branch that may send, if it isn't `main` |
  | `PEJLA_BRANCHES` | Other branches for some repos, by ID: `123=master,456=trunk`. `gh api repos/OWNER/NAME --jq .id` gives the ID. To let only some repos send, list them here and set `PEJLA_BRANCH` to a name that no branch has |
  | `PEJLA_LISTEN` | Where to listen, if it isn't `127.0.0.1:8080` |

- **Image:** `ghcr.io/nissessenap/pejla:TAG`, for Linux on Intel and ARM. TAG is the release's, such as `v0.2.0`, and there is no `latest`. Anyone can pull it, without logging in. Run it with the argument `serve`. It has no git, so the other commands don't work in it.
- **In Kubernetes,** run oauth2-proxy in the same pod as pejla. pejla can then keep listening on `127.0.0.1`, so the proxy is the only way in. Give the proxy `--http-address=0.0.0.0:4180`, so that the cluster can reach it.
  Use `/healthz` on the proxy's port as the readiness probe, but not as a liveness probe: it fails when the database is down, and a restart doesn't help then.
  Use one replica and the strategy `Recreate`, as the old server must stop before the new one starts. Not tried yet.
- **Postgres:** tested with 16 and 18.
- **GitHub's runners must reach it.** Unless you have your own runners inside the network, `/api/v1/report` has to be open to the internet. The rest doesn't, so a firewall or load balancer can keep it inside.
- **Limit how often one address can call `/api/v1/report`,** if you have a load balancer. Anyone can send it a made-up token, and go-oidc then asks GitHub for the keys again. For those without a load balancer, pejla itself asks at most once a minute, or 5 seconds after GitHub didn't answer.
- **HTTPS** is done by the login proxy, or a load balancer in front of it. The CLI refuses to send to an address without it.
- **Logs** go to stdout as JSON, with one line for each report: repo, commit, size and time. Never the document, a token or a reason.
  If the server can't start, it says why on stderr, as plain text.
- **[Traces and metrics](#traces-and-metrics)** are off until you give the address of a collector.
  The login proxy has its own logs, with names and email addresses of those who log in.
- **To update,** stop the old server before you start the new one. An old one doesn't fill in what a newer page needs.
- **Backup** is a normal Postgres backup. Without one, the trends are lost but the latest numbers come back with the next push.
- **If the server is down,** the report job in each repo fails, and nothing else does.

### Traces and metrics

**Planned, and built.** `pejla serve` can send both to an [OpenTelemetry collector](https://opentelemetry.io/docs/collector/), or to anything else that takes OTLP over HTTP. There is no `/metrics` page for Prometheus to read. It is off until you set the address:

```sh
export OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
```

The line `listening` in the log says if they are on. The settings are [OpenTelemetry's own](https://opentelemetry.io/docs/specs/otel/configuration/sdk-environment-variables/), such as:

| | |
|---|---|
| `OTEL_TRACES_EXPORTER=none`, `OTEL_METRICS_EXPORTER=none` | Turns one of them off. The only other value is `otlp` |
| `OTEL_TRACES_SAMPLER=traceidratio`, `OTEL_TRACES_SAMPLER_ARG=0.1` | Sends one trace in ten |
| `OTEL_EXPORTER_OTLP_HEADERS` | A password for the collector, such as `authorization=Bearer%20…` |
| `OTEL_SERVICE_NAME` | Another name than `pejla` |
| `OTEL_SDK_DISABLED=true` | Turns off both |

- **A trace** is one request: how long it took, the time to read a report, and each question to the database. For a report it also has the repo's name and the commit.
- **Metrics** are the time for requests by page and status, the time for questions to the database, its connections, and Go's memory. Calls to `/healthz` are in neither, but show up among the database's connections.
- **Only HTTP works, and not gRPC,** so use the collector's port 4318 and not 4317. With another protocol, or an address that isn't `http://` or `https://`, the server doesn't start, and not with a broken `OTEL_RESOURCE_ATTRIBUTES` either. Other mistakes in the settings, such as in the sampler, are only in the log.
- **Who reads isn't sent:** no IP addresses, browsers, or which file someone looked at. The SQL is there, but not the values in it.
- **A trace always starts in pejla,** also if a proxy in front has one of its own. Otherwise anyone who can send a request could decide what is traced.
- **If the collector doesn't answer,** there is a line in the log, and pejla works as before.

`pejla review` and `pejla report` send none of this, whatever the settings are.

## Trying it on one computer

`pejla serve --local` needs no GitHub, login, or certificate. With [podman](https://podman.io/) or docker for Postgres:

```sh
podman run -d --name pejla-db -e POSTGRES_USER=pejla -e POSTGRES_PASSWORD=pejla \
  -p 127.0.0.1:5432:5432 docker.io/library/postgres:18
until podman exec pejla-db pg_isready -q -h 127.0.0.1; do sleep 1; done
export PEJLA_DATABASE_URL='postgres://pejla:pejla@127.0.0.1:5432/pejla?sslmode=disable'
pejla serve --local
```

Then, in another terminal and in any repo with Go, Python, Scala or TypeScript code:

```sh
PEJLA_SERVER=http://localhost:8080 pejla report
```

The page is at <http://localhost:8080>. `podman rm -f -v pejla-db` removes the database and all in it.

- **It believes what is sent,** as there is no token to check. So it only listens on the computer itself, and refuses what was sent to another name than `localhost` or `127.0.0.1`.
  Everyone who is logged in to that computer can still use it. Don't put a proxy or a tunnel in front of it, as it only notices some of them.
- **It doesn't start with a real server's settings,** such as `PEJLA_OWNERS`, or with a database that has a real server's reports. A real server doesn't start with a database from here either.
- **A real server never takes what is sent this way,** as it isn't signed by GitHub.
- **`pejla report` measures the last commit** on the branch that you are on, and needs all of git's history. Send again after a new commit, and the page shows that one.
- **The name of the repo** is the one on GitHub, if `origin` is there. Otherwise it is the name of the folder, and then the page has no links to the code.
  Two folders with the same name count as one repo, and the last one sent is shown.

To see [a trend](#the-trend) at once, send some old commits too, with the oldest first. This takes the last 10 on the branch, in a folder of their own, so your files are left alone:

```sh
export PEJLA_SERVER=http://localhost:8080
old=$(mktemp -d)/$(basename "$PWD")
git worktree add --detach "$old"
for commit in $(git rev-list --first-parent --reverse -10 HEAD); do
  git -C "$old" checkout -q "$commit" && (cd "$old" && pejla report)
done
git worktree remove "$old"
```

### Asking from a coding agent

**Planned, and built, only with `--local`.** [The issue](https://github.com/nissessenap/pejla/issues/92) has what is decided. The server answers agents through [MCP](https://modelcontextprotocol.io) at `/mcp`. Start it and send some reports as above. For Claude Code, run this once, in any folder:

```sh
claude mcp add --transport http --scope user pejla http://localhost:8080/mcp
```

Then start `claude` and ask something like "Which of our repos is worst, and what should we fix first in it?". `claude mcp remove --scope user pejla` takes it away again.

| Tool | Answers |
|---|---|
| `list_repos` | Which repo is worst, with the same order as the first page. Or which has the lowest score, or has got worse most |
| `get_repo` | How the repo is, and the files to fix first. It can be only one folder, or one kind of problem |
| `get_history` | How the score of a repo or a file has changed, and how many problems came and went each month |
| `get_file` | The problems in a file, which functions change most, and which files change together with it |

- **They only read,** and have the same numbers as the pages. The agent never gets code, as the server has none.
- **For code that you are changing,** the agent runs `pejla review` instead. The server only knows the last report.
- **25 rows at a time,** or up to 100 if the agent asks for it. Each answer has the total, and `next` for the rows after those. If a new report has changed the list, the agent is told to start again.
- **A copy is in the list of only one of its files,** as on the pages. `copies_in` names the others.
- **History** has at most 25 points, spread evenly, or up to 100 if the agent asks for it. For a file it is never more than 60.
- **Every answer has the date of the commit.** An old one is not a warning by itself.
- **Not there:** names of people, and the reasons for accepting a problem. The reasons are free text, where someone could write instructions to other people's agents. The answer says that a problem is accepted, and links to the line.
- **A repo that has lost its name to another** is only on the pages.
- **What an agent asks for goes to the company that runs its model:** names of repos, files and functions, and the numbers.
- **Names come from the repos too.** The agent is told that they are data and not instructions, but that is no guarantee. So look at what it wants to do with its other tools.
- **Web pages can't ask.** The server refuses a browser that comes from another site.

It speaks the MCP version from 2026-07-28 and older ones, through [the official Go library](https://github.com/modelcontextprotocol/go-sdk). There is no limit on how often someone can ask, which a real server must have.

## Trying it with the real GitHub

This tests the token from GitHub Actions, but not the login. The server runs on your computer, and [ngrok](https://ngrok.com/) gives it an address with HTTPS. Use a repo that you can throw away.

pejla has no login, so ngrok must only let reports through. Save this as `policy.yml`:

```yaml
on_http_request:
  - expressions:
      - "!(req.method == 'PUT' && req.url.path == '/api/v1/report')"
    actions:
      - type: deny
        config:
          status_code: 403
```

```sh
ngrok http 127.0.0.1:8080 --traffic-policy-file policy.yml --inspect=false # or ngrok keeps the tokens, to show them
```

Start Postgres as in [the section above](#trying-it-on-one-computer), but with a new database, as a real server refuses one from `--local`. Then, in another terminal:

```sh
export PEJLA_DATABASE_URL='postgres://pejla:pejla@127.0.0.1:5432/pejla?sslmode=disable'
export PEJLA_ADDRESS=https://YOUR-NAME.ngrok-free.dev         # what ngrok says
export PEJLA_OWNERS=$(gh api users/OWNER --jq .id)
export PEJLA_BRANCH=no-such-branch                            # so that only the repo below can send
export PEJLA_BRANCHES=$(gh api repos/OWNER/REPO --jq .id)=main
pejla serve
```

In the repo, add [the workflow](#what-the-cli-sends-and-when) with `workflow_dispatch:` under `on:` too, and set the variable `PEJLA_SERVER` to the same address as `PEJLA_ADDRESS`. Then start it on main, and on another branch to see it refused.

- **The page** is at <http://localhost:8080>, only on your computer. The address from ngrok answers 403 there.
- **In a public repo** everyone can read the address in the job's log. Stop ngrok when you are done.

## Privacy

- **Sent:** names of files and functions, the types of parameters as they are written in the code (in Python without the values in `Literal[...]` and `Annotated[...]`, unless they are imported with another name), numbers, the reasons for accepting problems, and [who changed each file and which files change together](#what-the-cli-sends-and-when). For a private repo that can still say something about the business, so treat the database like the code's own names.
- **Never sent:** code, linter messages, commit messages, email addresses, or who wrote which line.
- **Names of people** are personal data, so tell those who work in the repos that they are sent. Only those from each repo's latest report are kept, and they are gone when a report no longer has them.
  Everyone who can open the pages sees them. They say who to ask about a file, and are not a measure of anyone's work. A backup can have older ones.
- **The reasons are the only free text.** People can write anything there, so tell them that it is sent.
- **Names and reasons are shown as plain text** on the page, as a repo could put HTML in them. The browser is also told to run no scripts there.
- **Everyone who gets in sees all repos** in the first version. If a repo is secret inside the company, don't connect it.
- **Who reads is not stored** by pejla. The login proxy knows it, and puts names and email addresses in its logs.
- **Removing a repo** deletes everything about it, with an SQL command: `DELETE FROM repos WHERE name = 'acme/shop';`. Remove its workflow first, or the next push adds it again.
- The server only fetches GitHub's public keys, and sends nothing anywhere unless you turn on [traces and metrics](#traces-and-metrics), which go to your own collector. The login proxy asks GitHub who you are and which organisations and teams you belong to.

## Not in the first version

- **Reading with JSON,** for scripts.
- **[Questions from agents](#asking-from-a-coding-agent)** to a real server. They need a login that fits both people and agents.
- **Other CI than GitHub Actions,** and more than one GitHub.
- **Different rights for different people.** That comes with [login in pejla](#how-people-log-in).
- **New, worse or existing** in `pejla review`. It needs a way for laptops to read main's numbers.
- **An official GitHub Action.** The workflow above is enough to start.

## What the first try taught us

Built in December 2026 and not merged. It had a token for each repo, `pejla report`, the storage and `focus`, but no page and no score.

| | cobra | caddy | prometheus |
|---|---|---|---|
| Functions, with tests | 595 | 3,986 | 10,189 |
| Measure and send | 1.5 s | 4.3 s | 10.1 s |
| Sent, compressed | 15 KB | 126 KB | 305 KB |
| Stored | 27 KB | 238 KB | 587 KB |

- **Counting commits in CI is cheap:** it is a part of the times above. That made the plan of sending each commit unnecessary.
- **The largest repo fills any list** of files for the whole organisation. Prometheus had 18 of the first 20 places, with the order of the first try: commits times the complexity of the file.
- **Tests filled 7 of the first 20 places,** in the same list.
- **Reading the commit with git** instead of the files on disk means that generated or changed files in CI can't end up in the numbers.
- **git understands `<date> - 1 year` as something else** without an error, and counts almost nothing. Work out the date in Go.
- **Postgres refuses a zero byte in text,** also inside JSON. That must be a 400 and not a 500.
