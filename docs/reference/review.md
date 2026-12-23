# Review: new, worse or existing

This compares two versions of the code by measuring both. The plan is now to compare with numbers that main has stored, see
[architecture](../architecture.md#in-one-repo-from-linters-to-one-list). What new and worse mean is the same, but matching by body needs the old code.

**Question:** can we show every problem in the functions a change touches, and tell new from old? (PoC 2)

## How it worked

`pejla review --base <ref>` compared the merge-base with the files on disk, also files not yet added to git. Limits are in
[counting rules](counting-rules.md).

| Word | Meaning |
|---|---|
| Touched | The function is new, or its code or argument types changed. Moving, renaming, reformatting or commenting it doesn't count |
| New | Over a limit now, and not before, or the function is new |
| Worse | Over before, and higher now, by any amount |
| Existing | Over before, and the same or lower now |

**Exit codes:** 0 when nothing is new or worse, 1 when something is, 2 for any error. Errors were a file that doesn't parse, a missing base, or a
git history that is too short.

**Matching a function with its old version,** in this order, each old function used once:

1. Same receiver, name and argument types, in the same file, then in the same folder
2. Same receiver and name, in the same file, then in the same folder
3. The same body, anywhere

Each finding had file, line, receiver, name, metric, kind, value before and after, and limit:

```json
{"file":"sub/a.go","line":10,"receiver":"*Server","name":"Run","metric":"cyclomatic","kind":"worse","before":11,"after":13,"threshold":9}
```

## How we tested it

- **Changes made on purpose** to functions in the test repos, 20 of each. Worse: more branches, nesting, arguments, lines. Harmless: move in the file, move to
  another file, rename, reformat, edit comments, add code above, simplify.
- **50 old commits** from caddy, cli, hugo and prometheus, picked at random. The findings were compared with a second counter,
  written separately on Go's parser.
- **A fresh agent** checked 40 random findings against the code.

## Result

- 80 of 80 worse changes were found, and 140 of 140 harmless ones were quiet.
- All 534 findings (75 new, 146 worse, 313 existing) equalled the separate count. All 40 checked by hand were right.
- Half of the reviews took under about 50 ms, with our own Go counter.

## What we learned

- **Don't comment every finding on a pull request.** Asked if a human reviewer would want each comment, two agents called 178 of 234 noise (76%). The
  list is for agents, and people need a summary.
- **A function moved to another folder and edited** shows up as new. So do functions of a type that is renamed.
- **One entry for each function,** with all its values, is better than one for each metric. Otherwise "existing" on one hides "worse" on another.
- **Say where:** the deepest line, and what adds most.
- **CI must choose the base.** Otherwise an agent can commit and then compare with its own commit.
- **`git diff` can run filters from the repo's config,** which can run a command or hide a change. Turn them off.
- **Any limit can be fooled,** by splitting a function in pieces without meaning or hiding arguments in a struct.
