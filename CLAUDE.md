# pejla

Go code-health tool: one binary (CLI, stdio MCP, CI step, optional server).
Design decisions live in `docs/adr/`; read them before changing architecture.

## Rules

- git access only through the git CLI as a subprocess, argv only, never a shell.
  Always pass `-c core.fsmonitor= -c core.hooksPath=/dev/null`, `--no-ext-diff`,
  `--no-textconv`, and put refs after `--end-of-options`.
- Read files only inside the repo root; resolve symlinks and reject paths that leave it.
- Fail closed: a parse or git error is an error, never a pass.
- No telemetry, no network calls from the CLI or MCP except to a server the user configured.
- Config that holds URLs or tokens comes from env or a human-edited file, never from an MCP tool.
- Test data must be public code. Never commit code, results or repo names from private repos.
- New ADR: copy `docs/adr/template.md`, next number, keep it short.
