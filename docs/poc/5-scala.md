# PoC 5: Scala

**Question:** does one mapping file per language work for Scala, and do our counting rules hold up?

## Build

A Scala mapping for `pejla analyze`, with the same output as Go.

Not included: Scala-specific bug patterns. WartRemover and Scapegoat do that.

## Check against

A small script using [scalameta](https://scalameta.org) that prints complexity and length per
`def`. Written from scratch in `poc/`, run through scala-cli. It counts 1, plus one for each:
`if`, `while`, `do`, `case`, `for` guard, `&&`, `||`. Nested `def`s are counted separately.

| Repo | Commit | Scala |
|---|---|---|
| gitbucket/gitbucket (QUICK) | `4053d8eb0b77d662ce40516fd820f7c161ed018f` | 2.13 |
| broadinstitute/cromwell | `a7bc23e0b7aed2313cff03f667b0c96e64feeec9` | 2.13 |
| softwaremill/bootzooka | `aa41c603918d8d195a75f1e8684c26e2f19c335b` | 3 |
| MAIF/otoroshi | `c02f8f14be5c30069843af8f80ddb837f2e33103` | 3 |
| lichess-org/lila | `f0a3c843cda1cc5966f8b6a604182aae73ebfce3` | 3 |

## Step 1: same rules as the script

Proves that we parse and find functions correctly.

## Step 2: our rules

| Code | Script | pejla |
|---|---|---|
| Guard on a `case` | +0 | +1 |
| Plain `for` loop | +0 | +1 |
| `for ... yield` | +0 | +0 |
| `{ case (a, b) => }`, one case, no guard | +1 | +0 |
| `match` with only simple arms | +1 per arm | +1 in total |
| `val f = x => ...` | not listed | its own function |
| Implicit and `using` parameters | - | not counted as arguments |

A simple arm is one expression without branches. Whether a lambda adds nesting is decided
here, from examples, and written down.

## Pass

- Step 1: same set of `def`s as the script; complexity and length at least 99% equal per
  repo; every mismatch has a cause.
- Files that scalameta can parse give no tree-sitter errors.
- Step 2: every difference from step 1 is explained by a row in the table above.
- Handwritten test files cover each row, nesting and argument count. They include
  typical API code: Pekko HTTP routes, tapir endpoints, Future chains. All made up.

## Kill

Below 95% in step 1 after the causes are understood, or tree-sitter fails on more than 1% of
the files scalameta can parse. If only Scala 3 fails, continue with Scala 2.

## You judge

The 20 functions with the biggest difference between step 1 and step 2: is our number more
reasonable?

## ADR

Scala counting rules.
