# 0003: Rank files by hotspot; the score is for people, not a target for agents

- Status: accepted
- Date: 2026-12-22

## Context

PoC 3 asked if hotspots (churn x complexity) and a 1-10 score point at files that later get
fixes, better than lines of code do. If the score did not, it was not to rank files.

## Decision

- `pejla hotspots` ranks by churn x complexity, and shows both numbers and the problem count.
  It answers "where do we often work in complex code", not "where are the bugs".
- The score does not rank files. It gives people an overview: how healthy is this app, per
  category and over time.
- Agents work from the list of problems, and the target is zero. They may see the score when they
  look at a whole repo, but it is never the instruction.
- A score for a whole repo must account for its size. How is not decided; CodeScene
  [weights each file by its lines of code](https://codescene.io/docs/guides/technical/code-health.html).
- Neither is described as predicting bugs.
- Generated files are left out. Test files are listed separately from other code.

## Evidence

`make poc-3` on branch `poc/3-hotspots`. Everything was chosen on caddy and cli; hugo and
prometheus were run once, at commit `4d07a44`. AUC: 0.5 is random, 1.0 is perfect.

| Final test | Score | Hotspot | Churn | Lines of code |
|---|---|---|---|---|
| hugo, 2024-12 to 2025-12 | 0.757 | 0.838 | 0.802 | 0.837 |
| hugo, 2025-12 to pin | 0.746 | 0.793 | 0.761 | 0.811 |
| prometheus, 2024-12 to 2025-12 | 0.778 | 0.830 | 0.798 | 0.824 |
| prometheus, 2025-12 to pin | 0.826 | 0.821 | 0.788 | 0.866 |

- Score: below lines of code in 4 of 4, by 0.04 to 0.08. No weights we tried changed that on the
  tuning repos.
- Hotspot: about equal to lines of code in 3 of 4, clearly below in one. Above churn alone in 4 of 4,
  by about 0.03.
- Churn equals `git rev-list` for 400 of 400 sampled files.

## Consequences

- Lines of code is the better single guess for where fixes land. A larger file has more code to
  fix, so this says little about whether its code is healthy.
- About half of the files have no problems and share the score 10, so the score can't order them.
- The first score formula was a poor target: one small problem gave 5.5, and a half-done split
  lowered it. A small cost per problem plus the part above the threshold fixes both.
- In very bad files one fix still hardly moves the score. Show the number of problems with it.

Limits: four Go repos; an estimated 35-45% of the fixes were missed when reading commit subjects;
differences of 0.02 are within the noise.

## Alternatives

- Rank by lines of code: better at finding fixes, but people can already see that without a tool,
  and it does not show where the work happens.
- Rank by churn alone: worse than hotspots in all four final tests.
