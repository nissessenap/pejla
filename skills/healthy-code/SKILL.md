---
name: healthy-code
description: Use when writing, changing or refactoring code in a repo that checks code health, before editing and before saying the work is done.
---

# Healthy code

Code that is easy to understand and safe to change is a goal of this task, as important as making it work. People and agents will read and change this code many times after you. The target is zero problems in the code you touch. "Better than before" and "it was already like that" are not done.

## How to work

1. **Look before you edit.** Run the check on the files you will change, and read the bad functions. If the function you must change is unhealthy, clean it up first, with the tests passing, and then make your change. Don't add one more branch to it.
2. **Take small steps.** Fix the worst part first. Run the tests and the check after each step.
3. **Check before you finish.** If a problem is left in code you touched, keep going. If you really can't fix one, say which and why. Never hide it or leave it out.

## What a good fix looks like

- Each new function does one thing, and its name says what. A reader can understand the caller without opening it.
- Return early instead of nesting. Put a rule that is used in several places in one place.
- Keep behaviour and the public API as they are, unless the task says otherwise.

## What is not a fix

The check is a signal, not the goal. These satisfy it and make the code worse:

- cutting a function in pieces named `part1`, `helper` or `doRest`, or that only make sense together
- packing unrelated arguments in a struct, or passing many variables along just to move a block out
- joining lines, or hiding branches in clever expressions
- turning a check off, or changing its limits
