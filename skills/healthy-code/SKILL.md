---
name: healthy-code
description: Use when writing, changing or refactoring code in a repo that checks code health, before editing and before saying the work is done.
---

# Healthy code

Code that is easy to understand and safe to change is a goal of this task, as important as making it work. People and agents will read and change this code many times after you.

"The check" is what this repo uses to find unhealthy code: pejla, a linter with limits, SonarQube, CodeScene. If you can't find one, say so, and judge by reading.

## Which job is it?

**A feature or a fix.** The target is zero problems in the functions you touch. If one you must change is unhealthy, clean it up first, in a commit of its own, and then make your change. Keep public functions as they are.

**A refactoring.** Settle the goal before you edit. If the task doesn't say, ask:

1. What are we trying to achieve?
   - **As good as it can get.** The target is zero problems. Public functions may change, however many files that touches, and you update every caller.
   - **As good as it can get without breaking others.** Public functions stay as they are. What can't be fixed without changing them stays in the list.
2. Does anyone outside this repo call the code? You can't update those callers.

If nobody can answer, take the second and say what it left.

## How to work

1. **Look.** Run the check on the files you will change and write down the result. Read the bad functions.
2. **Protect the behaviour.** A good result from the check says nothing about it. Where tests are missing, add them first, in a commit of their own. Leave what looks like a bug, and report it.
3. **Take one step.** Worst function first, one kind of change. Run the tests and the check. Keep the step if the code got better, not only the number, and commit it. Otherwise undo it.
4. **Read for what the check misses:** near copies, files that mix subjects, names that say nothing.
5. **Finish** when the goal is met on every file you touched. Run the check on the whole change against the base. List each problem that is left, with the reason.

In a refactoring of several files, keep a `PLAYBOOK.md`: which kinds of change worked here, when not to use them, and what failed. Read it first and improve it as you go.

## What a good fix looks like

- Each new function does one thing, and its name says what. A reader can understand the caller without opening it.
- Return early instead of nesting. Put a rule that is used in several places in one place.
- Arguments that travel together become a type when they are something with a name: a branch, a page, a committer. Look for an existing type first.

## What is not a fix

The check is a signal, not the goal. These satisfy it and make the code worse:

- cutting a function in pieces named `part1`, `helper` or `doRest`, or that only make sense together
- packing unrelated arguments in a type, or passing many variables along just to move a block out
- joining lines, or hiding branches in clever expressions
- turning a check off, changing its limits, or adding an exception

When only such a fix is left, stop. Say why, and suggest an exception for a person to accept.
