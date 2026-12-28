# Ideas for later

Small findings from the first design, in December 2026. **Nothing here is decided.** If something else turns out better, do that instead and change this page.

## Git

- **Use the git CLI and not [go-git](https://github.com/go-git/go-git).** [CLAUDE.md](../../CLAUDE.md) already says so, and this is why:

  | Reading the log | git | go-git |
  |---|---|---|
  | 500 commits, small repo | 0.11 s | 1.1 s |
  | 2,000 commits, large repo | 0.9 s, 180 MB | 12.2 s, 490 MB |

- **Follow only main,** with `--first-parent`. Otherwise the commits inside a branch are counted as well as the merge.
- **Follow renames in large commits too.** git stops looking for them above a limit. Our hotspot test used `-M -l1000`.

## Noise in hotspots

- **Lockfiles,** such as `go.sum`, `uv.lock` and `package-lock.json`, change often and say nothing about the code. Leaving them out also removes most commits from
  Dependabot and Renovate, without having to recognise bots.
- **Commits that only reformat** can be skipped, if the repo lists them in `.git-blame-ignore-revs`.
- **Very large commits** make unrelated files look connected, when looking for files that change together. The first design suggested skipping commits with more than about
  30 files.

Only the hotspot test has been run, and it didn't try any of these.

## Libraries for the server and UI

Not tried:

- **Postgres:** [pgx](https://github.com/jackc/pgx) to connect, and [sqlc](https://github.com/sqlc-dev/sqlc) to turn SQL into Go code.
- **UI:** [d3-hierarchy](https://github.com/d3/d3-hierarchy) for a map of hotspots, and [ECharts](https://github.com/apache/echarts) for trends.

## The pages, compared with CodeScene

From [CodeScene's documentation](https://docs.enterprise.codescene.io/latest/guides/index.html) on 2026-12-28. [The map](../server.md#the-map) is built. The rest is in the order that we would do it:

| Idea | What it answers | What it needs |
|---|---|---|
| **The trend of one file,** as in their [complexity trends](https://docs.enterprise.codescene.io/latest/guides/technical/complexity-trends.html) | Is the file getting worse, or did the refactoring last? | Nothing new. All reports are stored |
| **All repos in one picture,** as in their [portfolio](https://codescene.io/docs/4f-dashboard/4-factors-dashboard.html) | Which large repos are unhealthy? | Nothing new |
| **Files that change together,** their [change coupling](https://docs.enterprise.codescene.io/latest/guides/technical/change-coupling.html) | What is hard to change alone? | The CLI must count pairs of files in git and send them, and the format must have a place for them |
| **Which functions change most,** a part of their [X-Ray](https://docs.enterprise.codescene.io/latest/guides/technical/xray.html) | Where in a large file to start | The CLI must follow each function through git, which can be slow. Not tried |
| **Goals for a file,** such as "don't let it get worse" | What did we agree on? | A way to save from the page, so [login in pejla](../server.md#how-people-log-in) first |
| **Who knows a file,** and code that only one person knows | What happens when someone leaves? | Names from git. pejla [promises not to send who wrote what](../server.md#privacy), so it breaks a promise |

Not for us now: teams, delivery times and defects from Jira. They measure people and planning, and not whether the code is healthy.
