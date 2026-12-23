# 0005: We measure four things ourselves, with each language's own parser; other tools do the rest

- Status: accepted, to be rewritten together with the other ADRs
- Date: 2026-12-23

## Context

[ADR 0004](0004-wrap-existing-linters.md) says that problems come from existing linters. PoC 5 tried
that for Go and Scala, for complexity, nesting, function length and arguments.

## Decision

- pejla measures complexity, nesting, function length and arguments itself, with a real parser for the language:
  `go/ast` for Go ([ADR 0001](0001-parse-go-with-go-ast.md) stands), scalameta for Scala. This replaces
  the first line of the decision in ADR 0004. The rest of ADR 0004 stands.
- Everything else comes from existing tools, first duplicated code: `dupl` for Go, PMD's CPD for Scala.
- Every language counts by the same rules, and is checked against a tool made by others before we trust it.
- Three changes in how Scala is counted: `case _` adds nothing, like `default` in Go; a `for` loop
  without `yield` adds one, like `for` in Go; arguments of an overriding method are not a problem, as its
  author can't change them.
- The limits are starting values, not truths. A repo can set its own in a file that people edit, for the whole
  repo. A review shows when a limit changed. Counts are shown for each limit.
- At most 4 arguments, as before. The other limits stay.
- New: a file has at most 1,000 lines of code in Go and 600 in Scala, CodeScene's defaults. A review fails when a
  file goes over, or is over and grows.
- A person can accept a problem in one function, for one limit, with a reason, in the file with the limits. This replaces
  "there is no way to ignore a finding" in [ADR 0002](0002-review-lists-all-problems.md):
  - It stays in the list, marked as accepted with its value and reason. Agents don't have to fix it.
  - It can't grow: accepted at 8 arguments, 9 fails.
  - It still lowers the score. 10 means no problems and no exceptions.
  - An agent may suggest one, never add one. pejla can't stop an agent from editing the file, so a review lists
    every new exception for a person to approve.
- The skill comes first and the list helps it. A list with target zero and no skill is not a setup we recommend.
- Before a refactoring, the skill asks one question: what are we trying to achieve?
  - **As good as it can get:** the target is 10. Public functions may change, however many files that touches, as
    long as every caller is updated. "It breaks callers" is no reason for an exception.
  - **As good as it can get without breaking others:** public functions stay as they are. What can't be fixed without
    changing them stays in the list, and the agent may suggest an exception.
  - The skill also asks if anyone outside the repo calls the code, as an agent can't update those callers.
  - If the task already says, it doesn't ask. If nobody can answer, it takes the second and says what that left.
- Generated files are left out, but always listed. A header can be faked, so a review shows files that
  became generated.

## Evidence

PoC 5, branch `poc/5-wrapper`, `make poc-5`. One of its checks fails, nesting for Go.

| Go, hugo and prometheus | `golangci-lint` wrapped | Our own |
|---|---|---|
| Complexity, arguments | equal for 18,559 of 18,559 functions, after we rewrite the source first | - |
| Nesting | misses 878 of 1,067 deep functions: `range` loops don't count | - |
| Length | a comment at the end of a line makes a function shorter | comments don't matter |
| Code, without comments | 466 lines | 348 lines |
| Review of one changed file in hugo | 4.9 s | 0.2 s |

Scala has no linter we can use for nesting, so we wrote a counter with scalameta, run by Scalafix:

- Complexity and length equal an independent rule for 40,737 of 40,747 methods in five public repos. The
  other 10 write `a.&&(b)`, which only we count.
- Complexity, nesting and arguments equal SonarSource's analyser (the last LGPL release) for all 40,113
  functions compared, after 12 differences in counting rules. It found one bug in our counter.
- These two were measured before the three changes in counting. After them, every difference in the five repos
  still has a known cause.
- Linter settings and ignore comments in the repo have no effect.
- 58 of 58 made-up worse changes were found, and none of 51 harmless ones reported.

Trial in Scala: agents refactored three files of GitBucket (3,349 lines) in six setups, one run each. All
versions of a file were graded blind by two reviewers, except "nothing", which came last in an earlier round.
Details: [PoC 5](../poc/5-wrapper.md).

| Setup | Readable | Easy to change | Average rank of 5 | Other files changed | Cost |
|---|---|---|---|---|---|
| Skill only | 7.8 | 7.5 | 2.0 | 0 | $10.43 |
| Skill, playbook and list, at most 7 arguments | 7.6 | 7.5 | 2.2 | 11 | $9.76 |
| Skill, playbook and list, at most 4 | 7.3 | 7.1 | 2.7 | 27 | $19.59 |
| List only, at most 4 | 6.6 | 6.4 | 4.0 | 27 | $13.52 |
| List only, at most 7 | 6.2 | 5.8 | 4.2 | 11 | $8.15 |

- The skill made the largest difference. The limit mostly changed cost and how many callers had to change.
- At most 7 gave better code in two files when the skill was there. In the third, a file of 1,540 lines, it
  gave worse. The likely reason: long argument lists had made agents split it, and nothing else in the list did.
- Why 4 anyway: at 7, nothing asked agents to fix `getDiffs`, with exactly 7 arguments. At 4 they did, and a reviewer
  called one of the results "the best API change of all". The same reviewer said of a type made only to hold two
  arguments: "Not worth breaking a public function". If that is right depends on the goal, which is why the skill asks.
- The trial had one fixed answer: parameters may change if all callers are updated, names may not. The skill alone
  changed no other files. So the costs and grades above hold for that goal, and could differ for another.
- Everything together beat nothing in both languages (readable/easy to change): 7.4/7.5 against 6.8/5.9 in Scala, first
  round, and 7.9/8.2 against 6.9/6.2 in C ([ADR 0004](0004-wrap-existing-linters.md)).
- What reviewers missed most was not in the list: near copies that the check for copied code doesn't
  report, and files that mix subjects.

CodeScene's [default rules](https://helpcenter.codescene.com/articles/6084507-what-are-the-default-threshold-values-for-different-programming-languages)
for Go and Scala have 23 rules. Its limits for complexity, nesting and arguments are the same as ours; for the length of
a function it has 80 lines in Go and 70 in Scala. The trial's list had 4 of the rules in full and 2 in part. It had none
for file length, though all three files were over 600 lines of code.

## Not shown

- That 4 arguments with exceptions works. It was not tried.
- That asking for the goal gives better results. It was not tried.
- That the file limit makes agents split files well. The trial had none.
- That the list gives better code than the skill alone. It gives the same check every time, stops code from getting
  worse, and lets people follow it over time. The skill was not tested alone in C.
- That the small differences hold: one run per file and setup, one repo, and reviewers of the same model.

## Consequences

- A new language means a parser, a counter of a few hundred lines, and a tool to compare with.
- Scala needs Java and 74 MB of downloads, and a review takes 3-20 s. A clean install was not tested in one go.
- Flat lists still count hard: in lila, 51 of 178 methods over the complexity limit had about one line per
  `case`, before the changes in counting. The trial had none. Open.
- In an old repo the list is long: 117 functions in GitBucket's main code have more than 4 arguments. A review fails
  only on what is new or worse, so nobody has to fix them at once.
- Rules to add later, one at a time, each checked for false alarms first. None of them blocks the first version:
  - Limits known from CodeScene: several nested blocks in one function ("bumpy road"), complex conditions, average
    complexity of a file, constructor arguments, near copies, too many plain strings and numbers, blocks of asserts.
  - No limit known: files that mix subjects. CodeScene uses LCOM4.
- `val route = ...` outside a method is not measured in Scala. Open.

## Alternatives

- At most 7 arguments: half the cost with everything on, and fewer callers changed, but it lets real problems through.
- No exceptions: agents then make types that only hide the list.
- Exceptions as comments in the code, like CodeScene: closer to the function, but easy for an agent to add unseen.
- Exceptions that don't lower the score: the score would rise without better code.
- Wrap linters for these four: wrong for Go nesting, more code, slower.
- tree-sitter for Scala: no Java and no download. Not tested. The Scala counter can now tell us if it is right.
- SonarSource's analyser as the source: since November 2024 its licence forbids competing products.
