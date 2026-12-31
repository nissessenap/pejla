# pejla

Go code-health tool: one binary (CLI, CI step, and an optional server with web pages and a read-only MCP).
What we are building, and what is open: `docs/architecture.md`. Read it before changing architecture.
Test results: `docs/reference/`. They are findings, not decisions.

## Goal

Healthy code that people and coding agents can work in. A problem counts however small the
change was: show what is unhealthy now, and give agents a clear list and a target to reach.
Background and sources: the goal in `README.md`. If a task drifts from this, say so.

## Rules

- git access only through the git CLI as a subprocess, argv only, never a shell.
  Always pass `-c core.fsmonitor= -c core.hooksPath=/dev/null`, `--no-ext-diff`,
  `--no-textconv`, and put refs after `--end-of-options`.
- Read files only inside the repo root; resolve symlinks and reject paths that leave it.
- Fail closed: a parse or git error is an error, never a pass.
- No telemetry. The CLI makes no network calls except to a server the user configured,
  the auto-update check, and GitHub's token service when `pejla report` runs in GitHub Actions.
  Besides its database, `pejla serve` only calls GitHub, for the public keys that check those tokens,
  and the OpenTelemetry collector that its owner configured, if any. Never say who reads in traces or metrics.
- Auto-update is on by default and opt-out, and off in CI. Verify the signature before replacing
  the binary; the request must carry nothing about the user or repo.
- Config that holds URLs or tokens comes from env or a human-edited file, never from an MCP tool.
- PoC code lives on `poc/*` branches and never goes to `main`. The real implementation is a clean
  rewrite: don't read or copy PoC code for it.
- Test data must be public code. Never commit code, results or repo names from private repos.
- Decisions go in `docs/architecture.md`, marked decided, planned or open. Only a person moves something to decided.
