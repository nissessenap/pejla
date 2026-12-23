# Reference: what we tested, and how it went

These are test results and notes, **not decisions**. What we are building is in
[architecture.md](../architecture.md), and it may differ from what a test suggested at the time.

| Page | In short |
|---|---|
| [Existing tools](existing-tools.md) | No open source tool covers both agents and a whole organisation |
| [Agent trials](agent-trials.md) | Limits and a skill both gave better code. The skill made the largest difference in Scala |
| [Wrapping linters](wrapping-linters.md) | Worked for Go except nesting. Scala needed a small rule of our own |
| [Parsing Go](parsing-go.md) | tree-sitter rejects some valid Go. Go's own parser doesn't |
| [Review](review.md) | New, worse and existing problems can be told apart reliably |
| [Hotspots and score](hotspots-and-score.md) | Neither found later fixes better than file size |

All tests are small. They used public repos, and usually one run and one model. The test code is on local
`poc/*` branches that were not pushed when this was written. The full test plans are in the
[git history](https://github.com/NissesSenap/pejla/tree/a944d6e/docs/poc).
