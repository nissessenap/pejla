# PoC 3: hotspots and score

**Result:** no for both. Hotspots still beat churn alone: [ADR 0003](https://github.com/NissesSenap/pejla/blob/a944d6e/docs/adr/0003-hotspots-rank-score-does-not.md).

**Question:** do hotspots and a 1-10 score point at files that later need fixes, better than file size does?

If not, the score does not rank files.

## Build

- `pejla hotspots`: files ranked by churn x complexity, both shown next to the rank.
  From `git log --first-parent --numstat -M`.
- File score 1-10 from function problems. A file without problems scores 10. File size is not
  an input. Fixing any problem must raise the score, or an agent can't use it as a target.
- Default exclude list: lockfiles, generated and vendored code.

Not included: coupling, ownership, trends, database.

## Method

Look at a repo at a past date, rank its files, then see which ones were fixed afterwards.

- Files: non-test Go files that exist at the start date.
- "Fixed": touched by a first-parent commit whose subject marks it as a fix
  (`fix:`, `Fix ...`, `[BUGFIX] ...`). The exact pattern is set per repo before any
  ranking is run, and 20 matches per repo are read to check it.
- Rankings compared: score, hotspots, churn alone, lines of code alone.
- Measure: AUC. 0.5 is random, 1.0 is perfect.
- Two periods: 2024-12-01 to 2025-12-01, and 2025-12-01 to the pinned commit.

| Repo | Use | Files / fixed files, second period (first rough pattern) |
|---|---|---|
| caddy | choose weights | 212 / 75 |
| cli | choose weights | 747 / 144 |
| hugo | final test | 515 / 247 |
| prometheus | final test | 372 / 134 |

Pins are in PoC 1. Weights are fixed and committed before the final test, which runs once.

## Pass

- Churn equals an independent count (`git rev-list --count --first-parent <ref> -- <file>`)
  for 100 random files without renames.
- **Score:** AUC at least 0.02 above lines of code in at least 3 of the 4 final tests
  (2 repos x 2 periods), and not more than 0.02 below in the fourth.
- **Hotspots:** same rule, against lines of code.

The two are judged separately; one can pass without the other.

## Kill

- Score fails: don't rank files by it, show the list of problems instead.
- Hotspots don't beat churn alone (same 0.02 rule, set before the final test): rank by churn and show complexity beside it.

Four repos is a small sample. A pass means "worth keeping", not "proven".

## You judge

Do the top 10 hotspots look right in a repo you know?

## ADR

Score for ranking or not; hotspot formula; exclude list.
