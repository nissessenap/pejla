---
name: healthy-code
description: Use when healthy code is part of the goal - refactoring, cleaning up, or building a feature or a larger fix in a repo that checks code health. Read it before editing. Not for a small fix or one small function, unless the user asks for better code too.
---

# Healthy code

Code that is easy to understand and safe to change is a goal of this task, as important as making it work. People and agents will read and change this code many times after you.

"The check" is what this repo uses to find unhealthy code: pejla, a linter with limits, SonarQube, CodeScene. If you can't find one, say so, and judge by reading.

## Which job is it?

What the user wants to achieve decides how far to go.

**A small fix, or one small function.** Make only that change. Don't clean up old problems and don't accept them, unless the user asks for better code too. The rest of this skill is not for this job.

**A feature, or a larger fix.** The target is zero problems in the functions you touch, apart from those already accepted. If one you must change is unhealthy, clean it up first, in a commit of its own, and then make your change. Keep public functions as they are.

**A refactoring.** Settle the goal before you edit. If the task doesn't say, ask:

1. What are we trying to achieve?
   - **As good as it can get.** The target is zero problems, also counting accepted ones. Public functions may change, however many files that touches, and you update every caller.
   - **As good as it can get without breaking others.** Public functions stay as they are. What can't be fixed without changing them stays in the list.
2. Does anyone outside this repo call the code? You can't update those callers.

If nobody can answer, take the second and say what it left.

In both, look at the accepted problems too, such as those with `//nolint` or `pejla:accept`. With pejla, `--accepted` shows them. Fix those that have a good fix, and take the problem out of the comment, or the whole comment if nothing else is in it. If every fix would make the code worse, keep it accepted: then the target is missed by that one, and you say so when you finish.

## How to work

1. **Look.** Run the check on the files you will change and write down the result. Read the bad functions.
2. **Protect the behaviour.** A good result from the check says nothing about it. Where tests are missing, add them first, in a commit of their own. Leave what looks like a bug, and report it.
3. **Take one step.** Worst function first, one kind of change. Run the tests and the check. Keep the step if the code got better, not only the number, and commit it. Otherwise undo it.
4. **Read for what the check misses:** near copies inside functions, files that mix subjects, names that say nothing.
5. **Finish** when the goal is met on every file you touched. Run the check on the whole change against the base. List each problem that is left, also those you accepted, with the reason.

## Large refactorings: keep a playbook

When the work covers several files, or several agents or sessions, keep a `PLAYBOOK.md` in the repo. It carries what you learn in one file to the next.

- **Before each file:** read it, and use what fits.
- **After each file:** add what you learned. One entry per kind of change: when to use it, how, a short before and after from this repo, and when not to.
- **Write down what failed too,** and why, so nobody tries it again.
- **Correct it** when an entry turns out wrong. Keep it short enough to read every time.

Take one file at a time, and start with a small one to get the first entries.

## What a good fix looks like

- Each new function does one thing, and its name says what. A reader can understand the caller without opening it.
- Return early instead of nesting. Put a rule that is used in several places in one place.
- Values that are always passed together become a type, if the group has a natural name in this domain. Look for an existing type first.

## What is not a fix

The check is a signal, not the goal. These satisfy it and make the code worse:

- cutting a function in pieces that have no clear name, or only make sense together
- cutting it so that several functions parse or work out the same thing again, instead of passing the result on
- grouping unrelated values only to make a list shorter
- joining lines, or hiding branches in clever expressions
- turning a check off, leaving files out of it, changing its limits, or accepting a problem that has a good fix

When every fix left would make the code worse, leave the code and accept the problem in the linter's own way, such as `//nolint:gocyclo // flat list of cases, easy to read`. With pejla, copied code is accepted with `//pejla:accept copy; reason` above each copy, similar functions with `//pejla:accept similar; reason` above each of them, a long condition in Go with `//pejla:accept conditional; reason`, and every problem in Python, Scala and TypeScript in the same way, such as `# pejla:accept nesting; reason` in Python. Accept only that problem, and always give the reason. It is still a problem that is left, so list it when you finish.

Don't accept it, and only leave it in the list, when:

- it has a good fix that you may not make now, such as changing a public function
- the linter can't accept that problem without also hiding others
