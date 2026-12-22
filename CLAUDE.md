# pejla

Go code-health tool: one binary (CLI, stdio MCP, CI step, optional server).
Overview and quick decisions: `docs/architecture.md`. Larger decisions: `docs/adr/`.
Read them before changing architecture.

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
- No telemetry. The CLI and MCP make no network calls except to a server the user configured
  and the auto-update check.
- Auto-update is on by default and opt-out, and off in CI. Verify the signature before replacing
  the binary; the request must carry nothing about the user or repo.
- Config that holds URLs or tokens comes from env or a human-edited file, never from an MCP tool.
- PoC code lives on `poc/*` branches and never goes to `main`. The real implementation is a clean
  rewrite: don't read or copy PoC code for it. See `docs/poc/README.md`.
- Test data must be public code. Never commit code, results or repo names from private repos.
- Small decision: one row in `docs/architecture.md`. ADR only if contested, costly to reverse, or a PoC result.
- New ADR: copy `docs/adr/template.md`, next number, keep it short.
