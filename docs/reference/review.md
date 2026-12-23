# Review: new, worse or existing

Can we show every problem in the functions a change touches, and tell new from old? Tested in December 2026 on
caddy, cli, hugo and prometheus, with our own Go counter.

- 80 of 80 changes made worse on purpose were found. 140 of 140 harmless ones were quiet.
- On 50 old commits, all 534 findings (75 new, 146 worse, 313 existing) equalled an independent count.
- A fresh agent checked 40 findings against the code, and all were correct.
- Half of the reviews took under about 50 ms.

## What we learned

- **Matching functions works without line numbers:** by receiver, name and parameters first, then by looser matches. A
  function that is moved to another directory and edited shows up as new.
- **Don't comment every finding on a pull request.** Asked if a human reviewer would want each comment, agents called
  76% noise. The list is for agents, and people need a summary.
- **CI must choose the base.** Otherwise an agent can commit and then compare with its own commit.
- **`git diff` can run filters from the repo's config,** which can run a command or hide a change. Turn them off.
- **Any limit can be fooled,** by splitting a function in pieces without meaning or hiding arguments in a struct.
