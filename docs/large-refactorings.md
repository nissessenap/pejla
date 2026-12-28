# Before you let agents clean up a lot of old code

Draft. It builds on two small trials of our own in C and Scala ([agent trials](reference/agent-trials.md)).

No single number says that code got better. A list of problems with target zero gives agents a direction, but an
agent can reach zero and leave code that is harder to use. Try it on a small part first, then decide.

What we saw in Scala: raising one limit, from 4 to 7 arguments, almost halved the cost and spared callers in other
files. With a skill it gave better code in two files and worse in the third, probably because that limit had been
the only thing that made agents split a file of 1,540 lines. Describing good code in a skill mattered more than any limit.

## 1. Decide first

- **What are you trying to achieve?** The best code possible, even if a thousand files change? Or the best code
  possible without changing public functions? Both are fine, but an agent can't guess which. The first fits when all
  callers are in the repo, the second when others depend on your code.
- **What must not change?** Say which functions others call: plugins, other repos, a public API. Shortening an
  argument list there breaks code you can't see.
- **Do the limits fit this code?** A limit that suits new code can hit half of an old code base. Look at what each
  limit reports. If nearly everything comes from one limit, ask if fixing it is worth it.
- **What do the rules miss?** Write down everything you want agents to fix, and check that a rule reports each of
  them. Agents that work from a list mostly fix what is on it. In our Scala trial nothing reported long files, and we
  noticed only afterwards: with at most 7 arguments, a file of 1,540 lines stayed that long.
- **What do the tests cover?** Where they cover little, add tests before the refactoring, not with it.
- **What does good look like here?** Give agents that in words, such as a skill, and not only the list.

## 2. Try it on two or three files

Pick different kinds of files. Have a person read the results, and look at all of this together:

| Look at | Because |
|---|---|
| Problems left, for each limit | a total hides which limit drives the work |
| Tests, and that no expected result changed | cleaner code that does something else is worse |
| Changed public functions | the cost lands on someone else |
| New types and functions: does the name say something true? | arguments put in a bag only hide the list |
| Copies left | limits on single functions don't see them |
| Cost and time | it is paid once for each file |

Then change the limits or the instructions, and try again. Go on with the rest only when a person likes the result.

## 3. While it runs

- One kind of change in each commit, small enough to review and to undo.
- When every fix left would make the code worse, accept the problem [in a comment](guide.md#accept-a-problem), always give the reason, and list it for the person who reads the result.
- Stop and look again when the same kind of odd fix shows up in several files.
