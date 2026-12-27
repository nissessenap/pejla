# Reference: what we tested, and how it went

These are test results and notes, **not decisions**. What we are building is in
[architecture.md](../architecture.md), and it may differ from what a test suggested at the time.

| Page | Question | In short |
|---|---|---|
| [Existing tools](existing-tools.md) | Can we use a finished product? | None covers both agents and a whole organisation |
| [Linter output](linter-output.md) | What do linters give us, for the shared format? | Values are often in text, and sometimes missing |
| [Linter setup](linter-setup/README.md) | Which linters and settings find what? | Configs that worked on small test files |
| [Wrapping linters](wrapping-linters.md) | Can pejla get all numbers from linters? | Nearly all for Go, with revive. pejla counts the rest itself. Scala needed a rule of our own |
| [Format check](format-check.md) | Does real Python, Scala and TypeScript fit the format? | For functions and their problems, yes, with clearer rules. Python and TypeScript also need something that reads the code |
| [Counting rules](counting-rules.md) | What counts as complexity, nesting and so on? | Our rules for Go and Scala, CodeScene's limits |
| [Review](review.md) | Can we tell new, worse and existing problems apart? | Yes, with our own counter for Go. With linters, only as well as they count |
| [Hotspots and score](hotspots-and-score.md) | Do they point at the right files? How do we score a repo? | No better than file size. A repo score must count per function |
| [Agent trials](agent-trials.md) | What makes agents write better code? | Limits and a skill. The skill mattered most in Scala. For small changes in Go, pejla and the skill gave mixed results |
| [Ideas](ideas.md) | What should we remember for later? | Git, noise in hotspots, libraries. Nothing decided |

## Words we use

- **Problem:** a function or file over a limit, or a copied block. **Finding:** one such entry in a list.
- **Base:** the commit a change is compared with, normally where the branch left main (the merge-base).
- **New, worse, existing:** see [review](review.md).
- **Churn:** how many commits touched a file in the last 12 months. **Hotspot:** churn x complexity.
- **Playbook:** a file where agents write down which refactorings worked in this code, and which didn't.
- **Blind review:** graded by a fresh agent that didn't know how each version was made.

## Test repos

All public. "PoC 1-5" were our five proofs of concept, on 22-23 December 2026.

| Go | Commit | Scala | Commit |
|---|---|---|---|
| spf13/cobra | `7e347144575b` | gitbucket/gitbucket (2.13) | `4053d8eb0b77` |
| caddyserver/caddy | `5e8b49ad6fd1` | broadinstitute/cromwell (2.13) | `a7bc23e0b7ae` |
| cli/cli | `6fa5b58fbc9b` | softwaremill/bootzooka (3) | `aa41c603918d` |
| gohugoio/hugo | `798256f292c0` | MAIF/otoroshi (3) | `c02f8f14be5c` |
| prometheus/prometheus | `032e10b20723` | lichess-org/lila (3) | `f0a3c843cda1` |

## Rerunning a test

The test code is on the branch `poc/5-wrapper`, which contains all five PoCs. **It is only on Edvin's computer**, and will
be deleted when the new Scala rule has been checked against it. There, `make poc-1`, `poc-2`, `poc-3` and `poc-5` run the checks, and
`QUICK=1` a small part. It is only for checking these results: the real code is written from scratch, without
reading or copying it. The original test plans, with what counted as a pass, are in the
[git history](https://github.com/NissesSenap/pejla/tree/a944d6e/docs/poc).

The agent that ran a test usually also wrote it. The trials are small: one or two runs for each setup, one model
(Claude Opus 5.6), which also did the grading.
