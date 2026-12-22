# PoC 6: server fed by CI

**Question:** does "CI pushes metrics, the server never sees code" work for many repos?

Start only after 1-5 have been evaluated.

## Build

- `pejla report`: asks the server for the last recorded commit, sends metrics for newer ones.
- `pejla serve`: ingest API and Postgres. A token per repo.
- One read endpoint: hotspots for a repo.

"CI" is a local script that replays old merges. Not included: web UI, GitHub App, login,
real GitHub Actions.

## Test data

The 5 repos from PoC 1. Import history up to 100 merges before the pin, then replay those
100 one at a time, with all repos in parallel.

## Pass

- Server hotspots equal `pejla hotspots` on the same commit, for every repo.
- Sending the same report twice, two at the same time, or in the wrong order gives the
  same rows as sending each once in order.
- After a force push, the result equals a fresh import.
- No code in the payload: the schema rejects unknown fields, and a marker string put in
  function bodies and comments never shows up in requests or the database.
- A token for one repo can't read or write another repo.
- Oversized or invalid payloads are rejected and leave no partial data.
- Median report for one merge: under 5 s and under 100 KB.
- First import: under 10 minutes for each repo.

## Kill

Correct results need code on the server, or the client needs its own stored state between runs.
Then look again at option A, where the server reads GitHub.

## Settle on paper

- **Rollout.** Org rulesets only run workflows on `pull_request`, `pull_request_target` and
  `merge_group`
  ([docs](https://docs.github.com/en/enterprise-cloud@latest/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/available-rules-for-rulesets)),
  so they can't enforce a report on push to main. How do hundreds of repos get it?
- **Author identity.** Ownership views need it, and it is personal data. Default: don't send it.

## You judge

Is option B still the right choice, given the rollout answer?

## ADR

Option A or B; server schema; author identity.
