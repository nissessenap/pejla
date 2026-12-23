# Existing tools

**Question:** can we use a finished product, or parts of one, instead of building?

**How we did it,** on 2026-12-23: one agent for each tool read its documentation, licence and source. "Ran" means it also ran the tool in a container on small public
repos. For qlty and repowise we added a function that was bad on purpose (150 lines, deep nesting, 8 arguments), then broke the syntax of a file. We
have not run CodeScene itself.

| Tool | Tried on |
|---|---|
| SonarQube Community 26.12.0.136340 | cobra `7e34714`, gitbucket `4053d8e` |
| repowise 0.65.0 | go-chi/chi `7a71d40`, com-lihaoyi/cask `872dfbe` |
| qlty 0.682.1, CodeLore 0.30.0 | gin-gonic/gin `fb80bbd`, playframework/twirl `ad938fe` |

## Result

"Good" feedback names the function and the value, for code that isn't committed yet, in seconds. "Weak" doesn't do all of that.

| Tool | Feedback to agents | Hotspots from git | Whole organisation | Main problem for us |
|---|---|---|---|---|
| SonarQube Community 26.12 (ran) | Weak | None | A list of projects | No pull requests, Scala dropped |
| repowise 0.65.0 (ran) | Good | Yes | Paid | Passes files with syntax errors |
| qlty 0.682.1 (ran) | Good, 1-2 s | Paid | Paid | Passes files with syntax errors |
| Apache DevLake 1.0 (not run) | None | Possible with own SQL | Yes, in Grafana | No code quality data except from SonarQube |
| CodeLore 0.30.0 (ran) | Yes | Yes | None found | Doesn't measure complexity in Go or Scala |

- **SonarQube Community:** its default rules found 0 problems in cobra. With rules for size and complexity switched on it found 37. It has no pull request
  analysis, and nothing from git history in any edition. Scala
  [needs a plugin](https://docs.sonarsource.com/sonarqube-community-build/analyzing-source-code/languages/scala)
  that Sonar no longer maintains. The [licence of the analysers](https://www.sonarsource.com/license/ssal/) restricts
  use with AI, and we have not asked Sonar what that means for agents.
- **repowise:** found a function we made bad on purpose in all four languages. Missed it when it was a Go 1.27 generic
  method. We found no way to change its limits.
- **qlty:** ends with exit code 0 also when it finds problems. Has no limit for function length, and missed Go
  arguments written as `a, b int`. Its licence seems to allow internal use.
- **DevLake:** collects delivery data such as deployments and pull requests. Its tables for code quality have no
  functions and no nesting, and its file metrics have no date. Nothing takes code quality data from CI: its webhook is for deployments, issues and pull
  requests. A plugin outside its repo must be built for the exact version.
- **CodeLore:** its analysis of files that change together worked on gin. It has one main author, and was started in June 2026.

For linters, see [linter setup](linter-setup/README.md).

## CodeScene's skills

Read at commit `334510d` of [codehealth-mcp](https://github.com/codescene-oss/codehealth-mcp). Theirs cover which
files to fix first, what to test first and who owns the code; several need a paid plan. Ours covers what they don't
mention: the goal of a refactoring, breaking changes, and adding tests first.

## What CodeScene's own numbers say

- Its [whitepaper](https://codescene.com/hubfs/whitepapers/AI-Ready-Code-How-Code-Health-Determines-AI-Performance.pdf) reports at least 60% higher risk of defects when AI changes unhealthy
  code. The study only had code with a score of 7 or more. What it shows below that is a projection.
- Its [Street Fighter III article](https://codescene.com/blog/case-study-refactoring-at-scale-with-agents) went from 5.6 to 10.0 for about $4,000. The 70% fewer defects it
  mentions is an expected outcome, not a measured one.
