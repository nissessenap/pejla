# Hotspots and score

## Do they point at files that later get fixes?

(PoC 3) We ranked files as they were on a past date, then looked at which ones got a bug fix during the next year.

**The parts:**

- **Churn:** commits on main that touched the file in the 12 months before that date, following renames.
- **Complexity:** the complexity of all functions in the file, added up. **Hotspot** = churn x complexity.
- **Score:** see below.
- **Fixed:** touched by a commit whose subject looked like a fix, with a pattern set for each repo before any ranking.
- Tests and generated files were left out.

We chose everything on caddy and cli, then ran hugo and prometheus once. The number (AUC) is the chance that a fixed file ranks above one that
wasn't: 0.5 is random, 1.0 is perfect.

| Final test | Score | Hotspot | Churn | Lines of code |
|---|---|---|---|---|
| hugo, 2024-12 to 2025-12 | 0.757 | 0.838 | 0.802 | 0.837 |
| hugo, 2025-12 to the tested commit | 0.746 | 0.793 | 0.761 | 0.811 |
| prometheus, 2024-12 to 2025-12 | 0.778 | 0.830 | 0.798 | 0.824 |
| prometheus, 2025-12 to the tested commit | 0.826 | 0.821 | 0.788 | 0.866 |

- **Neither beats lines of code.** The score lost in all four. Hotspots were about equal in three, and worse in one.
- **Hotspots beat churn alone** in all four, by about 0.03. They show something size doesn't: where we often work in complex code.
- repowise reports the same for its own score: 0.737 against 0.742 for file size.

Limits: four Go repos. Only commit subjects were read. An agent read 20 matches and 20 other commits for each repo: the matches were nearly all fixes, but an estimated
34-47% of all fixes were missed.

## The score for one file

Every value over a limit costs a little for being over, plus how far over it is. The costs of all functions in the file are added up:

```
cost  = 0.25 + (value - limit) / limit
P     = all costs added up
score = 1 + 9 / (1 + P / 4)
```

| File with | Score |
|---|---|
| No problems | 10 |
| One function with complexity 9, just at the limit | 9.5 |
| Two functions with complexity 10 | 8.6 |
| One function with complexity 18 | 7.9 |
| Ten problems just at the limit | 6.5 |
| One function with complexity 52 | 5.0 |

- **Any fix raises the score,** and splitting one bad function in two better ones pays off. Our first formula failed at that: one small problem gave 5.5, and
  a half-done split lowered the score.
- **The four limits weigh the same.** No weights we tried made the score beat lines of code.
- **In a very bad file one fix hardly shows,** so show the number of problems too.
- About half of the files have no problems and score 10.

## The score for a whole repo

Not solved. On 2026-12-23 we tried four ways to use the same formula on the five Go repos, without tests and generated files:

| Repo | Functions | With a problem | Everything added up | Average file | Average file, by lines | Per 100 functions |
|---|---|---|---|---|---|---|
| cobra | 270 | 10.0% | 1.7 | 7.8 | 5.4 | 2.6 |
| caddy | 2,285 | 16.5% | 1.1 | 7.9 | 5.4 | 2.0 |
| cli | 3,953 | 19.1% | 1.0 | 8.4 | 6.6 | 2.3 |
| hugo | 5,684 | 11.4% | 1.0 | 8.5 | 6.6 | 2.8 |
| prometheus | 6,009 | 15.5% | 1.0 | 8.2 | 5.1 | 2.3 |

"Everything added up" uses one `P` for the whole repo. "By lines" weighs each file's score by its lines. "Per 100 functions" uses
`P = 100 x all costs / number of functions`.

- **Everything added up** punishes size: any large repo ends at 1. The number of functions has to be part of it.
- **Average file** looks better than it is, as the many small files without problems pull it up.
- **By lines** is how CodeScene [describes its average](https://codescene.io/docs/guides/technical/code-health.html): large files count more.
- **Per 100 functions** doesn't depend on size: the two repos with the smallest share of functions with a problem score best. But all are between 2.0 and 2.8, as
  `P / 4` was chosen for one file.

The same "per 100 functions" for one category at a time says more than one number, as it shows what to work on:

| Repo | Complexity | Nesting | Arguments | Length |
|---|---|---|---|---|
| cobra | 4.0 | 7.2 | 10.0 | 4.0 |
| caddy | 2.3 | 6.6 | 8.6 | 4.2 |
| cli | 2.8 | 8.1 | 7.1 | 5.1 |
| hugo | 3.5 | 7.1 | 9.2 | 6.4 |
| prometheus | 2.8 | 7.6 | 6.6 | 5.1 |

**Next to try:** a score from 1 to 10 for each category, per number of functions, with a scale chosen so that good and bad repos differ clearly. Then the total from those.
Lengths here include comments and blank lines.
